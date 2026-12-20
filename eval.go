// Copyright (c) 2026 The liustack/beastjs Authors.
// SPDX-License-Identifier: MIT
// Use of this source code is governed by the MIT license in LICENSE at the
// root of this repository.

package beastjs // import "github.com/liustack/beastjs"

// Evaluating source and bytecode, compiling, and the queue of jobs.

import (
	"context"
	"errors"
	"fmt"
	"unicode/utf8"
)

// Eval evaluates javascript, a script, and returns its value as a Go value:
//
//	javascript              Go
//	----------              --
//	null                    nil
//	undefined               Undefined{}
//	a boolean               bool
//	a number                float64
//	a string                string, a lone surrogate as U+FFFD
//	a BigInt                *big.Int
//	an object, an array     *Object, its JSON
//	a symbol and the rest   Unsupported{}
//
// A number is a float64, whole or not, as encoding/json gives one to an any:
// 1 + 1 is float64(2). An exception is returned as an [*Error]. A module runs
// with [VM.EvalModule].
//
// ctx is the context of the call, as for every method that evaluates a
// script or calls a function.
// When it is done already, the method runs no javascript and returns the
// error of a stop, which drops the jobs queued as any stop does. When it
// ends during the call, javascript stops at its next poll. Its deadline
// stops the call as the eval timeout does ([Options.Timeout]), whichever
// comes first. Once the call has returned, the end of ctx changes nothing,
// so a context canceled late never stops a later call. The error of a stop matches ctx.Err(), or
// [context.DeadlineExceeded] for the eval timeout, with [errors.Is]. A stop
// leaves nothing of the call's async work to the next call (see
// docs/reference/api.md). In a Go function that javascript called, ctx can only
// bring the stop of the outermost call nearer: when it ends, that call
// stops too. A ctx that can never end, as context.Background(), costs
// nothing.
func (m *VM) Eval(ctx context.Context, javascript string) (r any, err error) {
	if err = m.enterCtx(ctx); err != nil {
		return nil, err
	}
	defer m.leave(&err)
	v, err := m.jsEval(evalName, javascript, evalGlobal)
	if err != nil {
		return nil, err
	}
	return m.value(m.settled(v), true)
}

// EvalValue is [VM.Eval] that returns the value as a [Value], which the caller
// frees.
func (m *VM) EvalValue(ctx context.Context, javascript string) (r Value, err error) {
	if err = m.enterCtx(ctx); err != nil {
		return r, err
	}
	defer m.leave(&err)
	return m.evalValue(evalName, javascript)
}

// EvalFileValue is [VM.EvalValue] with name as the file of the script: its
// stack frames and its syntax errors show name where those of the other Eval
// methods show <eval>. No file is read. name is cleaned first: to valid
// UTF-8 of one line, with no control character, U+2028 or U+2029 (each
// becomes U+FFFD), of at most 1,024 bytes (cut where a character starts). An
// empty name is <eval>. A comment "//# sourceURL=NAME" in the script names
// its frames, and its syntax errors after the comment, NAME in place of
// name, as in V8, NAME cleaned the same way, and so does one in the code of
// eval and new Function. Only the name shown changes: the base of import()
// goes by name.
func (m *VM) EvalFileValue(ctx context.Context, name, javascript string) (r Value, err error) {
	if err = m.enterCtx(ctx); err != nil {
		return r, err
	}
	defer m.leave(&err)
	return m.evalValue(cleanEvalName(name), javascript)
}

// evalValue evaluates javascript, a script, as the file name, inside a call
// (enter).
func (m *VM) evalValue(name, javascript string) (Value, error) {
	v, err := m.jsEval(name, javascript, evalGlobal)
	if err != nil {
		return Value{}, err
	}
	if v = m.settled(v); isException(v) {
		return Value{}, m.errFromException()
	}
	return Value{vm: m, v: v}, nil
}

// EvalModule evaluates javascript as an ES module named name and runs it to
// its end: its top-level await, the jobs it waits for, and the async Go
// functions ([Async]) it waits for, as [VM.RunUntilIdle] waits for them. What
// the module throws, or the rejection of an await it does not catch, is the
// error. A top-level await that nothing can settle any more, with no job left
// and no async Go function in flight, is an error too, which
// [ErrNeverSettles] matches. The jobs the module queued and did not wait for
// stay queued, for RunUntilIdle.
//
// name is the module's name: another module imports it by that name, and
// import.meta and import() go by it. Its stack frames and syntax errors show
// it, as for [VM.EvalFileValue]. A name EvalFileValue would clean is an
// error, and nothing runs: the name is what tells a module apart. An empty
// name is <eval>. Two modules of the same name both run, and import.meta and an
// import of that name find the first.
//
// ctx bounds the module and the wait as for any call (see [VM.Eval]). The
// eval timeout counts the time javascript runs, and not the wait for a Go
// function, while the deadline of ctx counts both: with no deadline and no
// cancel, an async Go function that never returns keeps EvalModule waiting.
// From a Go function that javascript called, EvalModule waits for no async
// Go function, and a module with a top-level await runs the jobs already
// queued, those of the script that called the Go function too, in the middle
// of that script.
func (m *VM) EvalModule(ctx context.Context, name, javascript string) (err error) {
	clean := cleanEvalName(name)
	if name != "" && clean != name {
		return fmt.Errorf("beastjs: EvalModule: the module name %.64q is not usable: %s", name, evalNameFault(name))
	}
	if err = m.enterCtx(ctx); err != nil {
		return err
	}
	defer m.leave(&err)
	v, err := m.jsEval(clean, javascript, evalModule)
	if err != nil {
		return err
	}
	if v = m.settled(v); isException(v) {
		return m.errFromException()
	}
	r, err := m.await(v, m.asyncWait(ctx), errAwaitPending)
	if err != nil {
		return err
	}
	m.jsFreeValue(r)
	return nil
}

// asyncWait returns ctx for the await of a module in an outermost call,
// which applies the results of async Go functions and waits for them, and
// nil inside a call, from a Go function javascript called, where none is
// applied, as for Await.
func (m *VM) asyncWait(ctx context.Context) context.Context {
	if m.entered == 1 {
		return ctx
	}
	return nil
}

// EvalBytecode loads b, bytecode of [VM.Compile] or [VM.CompileModule], runs
// it and returns its value as [VM.Eval] does. this is the global object. A
// module runs to its end as with [VM.EvalModule], the async Go functions it
// waits for too, and its value is undefined: the eval timeout does not count
// that wait, and the deadline of ctx does. Loading, running and converting
// the value are one call, inside the eval timeout. m holds b until it is
// closed (see [SharedBytecode]): the source text and line tables of its
// functions stay in b, not in the memory of m.
//
// The format of bytecode belongs to the version of this module that made
// it: load it only with the same version (see the package documentation).
// Nothing in it is checked: never load bytecode from a source you do not
// trust.
func (m *VM) EvalBytecode(ctx context.Context, b *SharedBytecode) (r any, err error) {
	if err = m.enterCtx(ctx); err != nil {
		return nil, err
	}
	defer m.leave(&err)
	v, err := m.runShared(m.asyncWait(ctx), b)
	if err != nil {
		return nil, err
	}
	return m.value(v, true)
}

// runBytecode reads bytecode and runs it, inside a call (enter), copying all
// of it into m, for the tests that load bytecode so.
func (m *VM) runBytecode(wait context.Context, bytecode []byte) (jsValue, error) {
	obj, err := m.jsReadObject(bytecode, readObjBytecode)
	if err != nil {
		return exception, err
	}
	return m.evalBytecode(wait, obj)
}

// evalBytecode runs obj, a script or a module that was read from bytecode,
// and returns its value. It takes obj. It runs inside a call (enter).
func (m *VM) evalBytecode(wait context.Context, obj jsValue) (jsValue, error) {
	if isException(obj) {
		return exception, m.errFromException()
	}
	var v jsValue
	if tag(obj) == tagModule {
		if m.jsResolveModule(obj) < 0 {
			m.jsFreeValue(obj)
			return exception, m.errFromException()
		}
		// What fails here stays pending, as qjs leaves it.
		m.setImportMeta(obj)
		// JS_EvalFunction takes obj: the Dup keeps the module for
		// freeTopLevel once it has run.
		dupValue(obj)
		defer m.jsFreeValue(obj)
		v = m.settled(m.jsEvalFunction(obj))
		if !isException(v) {
			var err error
			if v, err = m.await(v, wait, errAwaitPending); err != nil {
				return exception, err
			}
			// A module that failed or still waits keeps its top level.
			m.freeTopLevel(obj)
		}
	} else {
		v = m.settled(m.jsEvalFunction(obj))
	}
	if isException(v) {
		return exception, m.errFromException()
	}
	return v, nil
}

// errAwaitPending is the error of a module whose top-level await is still
// pending once no job is left to run, which ErrNeverSettles matches.
var errAwaitPending error = awaitPending{}

// awaitPending is the type of errAwaitPending.
type awaitPending struct{}

func (awaitPending) Error() string {
	return "beastjs: the module's top-level await is still pending and no job is left to run"
}

// Is makes ErrNeverSettles match it.
func (awaitPending) Is(target error) bool { return target == ErrNeverSettles }

// await runs the jobs of m until the promise v settles, and returns its value
// or its error. It takes v. The first job that fails is the error, once v is
// fulfilled. An uncatchable error ends it at once, and the jobs after it stay
// queued. It does not use js_std_await of qjs, which read state a VM never
// made when the queue ran dry, and printed the jobs that failed to stderr.
//
// With ctx, for Await and the top-level await of a module in an outermost
// call, it also applies the results of async Go functions, one each time the
// queue of jobs is empty, and waits for one while ctx allows (nextResult).
// Without, inside a call, it waits for none. pending is the error of a v
// that nothing can settle any more.
func (m *VM) await(v jsValue, ctx context.Context, pending error) (jsValue, error) {
	defer m.jsFreeValue(v)
	var jobErr error
	for {
		switch m.jsPromiseState(v) {
		case promiseFulfilled:
			if jobErr != nil {
				return exception, jobErr
			}
			return m.jsPromiseResult(v), nil
		case promiseRejected:
			m.jsThrow(m.jsPromiseResult(v))
			return exception, m.errFromException()
		case promisePending:
			m.endJob()
			r := m.jsExecutePendingJob()
			if r == 0 {
				if ctx != nil {
					applied, err := m.nextResult(ctx)
					if err != nil {
						return exception, err
					}
					if applied {
						continue
					}
				}
				if jobErr == nil {
					return exception, pending
				}
				return exception, errors.Join(pending, jobErr)
			}
			if r > 0 && !m.uncatchablePending() {
				continue
			}
			e, uncatchable := m.takeException()
			if uncatchable {
				return exception, e
			}
			if jobErr == nil {
				jobErr = e
			}
		default:
			// Not a promise.
			return dupValue(v), nil
		}
	}
}

// Compile compiles javascript, a script, to bytecode, which [VM.EvalBytecode]
// runs on m or on any other VM, as many times as it is loaded. name is the
// file of the script, as for [VM.EvalFileValue]. The format of the bytecode
// belongs to the version of this module: [SharedBytecode.Bytes] gives it to
// store, for the same version to load. Compiling is inside the eval timeout.
func (m *VM) Compile(ctx context.Context, name, javascript string) (*SharedBytecode, error) {
	return m.compile(ctx, cleanEvalName(name), javascript, evalGlobal)
}

// CompileModule is [VM.Compile] of an ES module named name, as
// [VM.EvalModule] names one: a name EvalModule refuses is an error.
func (m *VM) CompileModule(ctx context.Context, name, javascript string) (*SharedBytecode, error) {
	clean := cleanEvalName(name)
	if name != "" && clean != name {
		return nil, fmt.Errorf("beastjs: CompileModule: the module name %.64q is not usable: %s", name, evalNameFault(name))
	}
	return m.compile(ctx, clean, javascript, evalModule)
}

// compile compiles javascript as the file name with flags, and copies the
// bytecode for VMs to load.
func (m *VM) compile(ctx context.Context, name, javascript string, flags int) (b *SharedBytecode, err error) {
	code, err := m.compileBytes(ctx, name, javascript, flags)
	if err != nil {
		return nil, err
	}
	return NewSharedBytecode(code)
}

// compileBytes is compile, with the bytecode as it is written.
func (m *VM) compileBytes(ctx context.Context, name, javascript string, flags int) (b []byte, err error) {
	// m stays entered until the bytecode is written and the function freed:
	// the call of eval is one inside it.
	if err = m.enterCtx(ctx); err != nil {
		return nil, err
	}
	defer m.leave(&err)
	v, err := m.eval(name, javascript, flags|evalFlagCompileOnly, true)
	if err != nil {
		return nil, err
	}
	defer m.jsFreeValue(v)
	if isException(v) {
		return nil, m.errFromException()
	}
	return m.writeBytecode(v)
}

// eval evaluates javascript as the file name as the eval methods do, in a
// call of its own, and returns its value, the exception marker when it
// threw. inner is set when the code of the package calls it inside a call
// (enterFor).
func (m *VM) eval(name, javascript string, flags int, inner bool) (r jsValue, err error) {
	if err = m.enterFor(nil, inner); err != nil {
		return exception, err
	}
	defer m.leave(&err)
	v, err := m.jsEval(name, javascript, int32(flags))
	if err != nil {
		return exception, err
	}
	return m.settled(v), nil
}

// writeBytecode returns the bytecode of v, a compiled script or module.
func (m *VM) writeBytecode(v jsValue) ([]byte, error) {
	b, ok := m.jsWriteObject(v)
	if !ok {
		return nil, m.errFromException()
	}
	return b, nil
}

// maxPendingJobs is how many jobs RunUntilIdle runs at most in one call.
const maxPendingJobs = 1 << 20

// runPending runs the jobs queued in m as RunUntilIdle does, but applies no
// result of an async Go function and waits for none, and returns how many
// ran: for the check of internal/stress that a stop left no job
// (vmtune.PendingJobs), and for the tests that count jobs.
func (m *VM) runPending(ctx context.Context) (n int, err error) {
	if err = m.enterCtx(ctx); err != nil {
		return 0, err
	}
	defer m.leave(&err)
	return m.runJobs(nil)
}

// errIdleInCall is the error of RunUntilIdle inside a call into the VM.
var errIdleInCall = errors.New("beastjs: RunUntilIdle inside a call into the VM, such as from a Go function javascript called: call RunUntilIdle from the Go code that called the VM")

// RunUntilIdle runs the jobs queued in m, the reactions of promises and what
// follows an await, and applies what its async Go functions return
// ([Async]), waiting for the calls in flight, until no job is left and no
// call is in flight, or ctx is done. Nothing runs them on its own: a program
// that uses promises calls it, such as after each call that starts work, and
// a pool after each render. What a result or a job starts is run and waited
// for too. With no async Go function in flight, it runs the jobs and returns.
//
// A job that throws does not stop the others, and the first such exception
// is the error: the VM is good after it. A throw in a then callback is no
// such job: it rejects the promise then returned. A queue that keeps feeding
// itself is cut after 1,048,576 jobs, with an error.
//
// ctx bounds RunUntilIdle as it bounds any call (see [VM.Eval]). The eval
// timeout counts the time javascript runs, and not the wait for a Go
// function, while the deadline of ctx counts both: with no deadline and no
// cancel, a Go function that never returns keeps RunUntilIdle waiting. A
// stop of any kind, ctx done before or during the call, the eval timeout or
// running out of memory, drops the jobs left and the calls in flight, so
// nothing of them runs later, as at the end of any call a stop ends (see
// docs/reference/api.md). After the panic of a Go function the jobs left stay
// queued.
//
// RunUntilIdle is for the Go code that uses m, not for a Go function that
// javascript called: there it returns an error, as jobs never run in the
// middle of a script.
func (m *VM) RunUntilIdle(ctx context.Context) (err error) {
	if err = m.enterCtx(ctx); err != nil {
		return err
	}
	defer m.leave(&err)
	if m.entered != 1 {
		return errIdleInCall
	}
	_, err = m.runJobs(ctx)
	return err
}

// runJobs runs the jobs queued in m until none is left, inside a call
// (enter), and returns how many it ran. With ctx, for RunUntilIdle, it also
// applies the results of async Go functions, one each time the queue of jobs
// is empty, and waits for one while ctx allows (nextResult). The first job
// that throws is the error, once the others ran. An uncatchable error ends
// it at once.
func (m *VM) runJobs(ctx context.Context) (n int, err error) {
	for n < maxPendingJobs {
		m.endJob()
		r := m.jsExecutePendingJob()
		if r == 0 {
			if ctx != nil {
				applied, e := m.nextResult(ctx)
				if e != nil {
					return n, e
				}
				if applied {
					continue
				}
			}
			return n, err
		}
		n++
		if r > 0 && !m.uncatchablePending() {
			continue
		}
		e, uncatchable := m.takeException()
		if uncatchable {
			return n, e
		}
		if err == nil {
			err = e
		}
	}
	if err == nil {
		err = fmt.Errorf("beastjs: aborted draining after %d pending jobs", maxPendingJobs)
	}
	return n, err
}

// GlobalObject returns the global object of m, which the caller frees.
func (m *VM) GlobalObject() (r Value) {
	defer m.unclaim(m.hold())
	return Value{vm: m, v: m.jsGetGlobalObject()}
}

// maxEvalName is the most bytes of the name of an eval (cleanEvalName).
const maxEvalName = 1024

// cleanEvalName returns the file name the engine is given for name: <eval>
// for none, and else name as valid UTF-8 of one line, each character that is
// a control character (U+0000 to U+001F, U+007F, U+0080 to U+009F), U+2028
// or U+2029, and each byte that starts no valid character, made U+FFFD, cut
// before the first character that would take it past maxEvalName bytes. A
// stack takes a line for each frame, and the engine reads the name as a C
// string. A name that needs none of it is returned as it is.
func cleanEvalName(name string) string {
	if name == "" {
		return evalName
	}
	if len(name) <= maxEvalName && printableASCII(name) {
		return name
	}
	b := make([]byte, 0, min(len(name)+8, maxEvalName))
	for _, c := range name {
		if badNameChar(c) {
			c = utf8.RuneError
		}
		if len(b)+utf8.RuneLen(c) > maxEvalName {
			break
		}
		b = utf8.AppendRune(b, c)
	}
	return string(b)
}

// printableASCII reports whether every byte of s is from 0x20 to 0x7e.
func printableASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < 0x20 || s[i] > 0x7e {
			return false
		}
	}
	return true
}

// badNameChar reports whether c has no place in a file name of a stack.
func badNameChar(c rune) bool {
	return c < 0x20 || c == 0x7f || (c >= 0x80 && c < 0xa0) || c == 0x2028 || c == 0x2029
}

// evalNameFault says why cleanEvalName changes name.
func evalNameFault(name string) string {
	if !utf8.ValidString(name) {
		return "it is not valid UTF-8"
	}
	for _, c := range name {
		if badNameChar(c) {
			return "it has a control character, U+2028 or U+2029"
		}
	}
	return fmt.Sprintf("it is longer than %d bytes", maxEvalName)
}
