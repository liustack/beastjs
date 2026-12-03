// Copyright (c) 2026 The liustack/beastjs Authors.
// SPDX-License-Identifier: MIT
// Use of this source code is governed by the MIT license in LICENSE at the
// root of this repository.

package beastjs // import "github.com/liustack/beastjs"

// Async Go functions: RegisterAsyncFunc, whose Go function runs on a
// goroutine of its own while javascript gets a promise, and Await, which runs
// the jobs of a VM and applies what those functions return until a promise
// settles. Nothing runs on its own: the goroutine of a call never touches the
// VM, and puts what it returns in a queue that only Await reads, on the
// goroutine that runs the VM.

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"sync"
	"time"
	"unsafe"
)

// maxAsyncCalls is the most calls of async Go functions a VM has in flight,
// from their start to the Await that applies what they return. Each holds a
// goroutine and its arguments in Go, outside the memory limit, so a script
// that starts calls in a loop is held to this many: the next call is
// rejected.
const maxAsyncCalls = 1024

// ErrNeverSettles matches, with [errors.Is], the error of a [VM.Await] whose
// promise is still pending when no job is left and no call of an async Go
// function is in flight: nothing can settle it any more.
var ErrNeverSettles = errors.New("beastjs: Await: the promise is pending, and no job is queued and no async Go function is running that could settle it")

var (
	errAwaitInCall = errors.New("beastjs: Await inside a call into the VM, such as from a Go function javascript called: call Await from the Go code that called the VM")
	errAwaitNilCtx = errors.New("beastjs: Await of a nil context.Context: pass context.Background() or a context with a deadline")
)

var contextType = reflect.TypeFor[context.Context]()

// awaitWaitHook, when set by a test, is called as an Await is about to wait.
var awaitWaitHook func()

// RegisterAsyncFunc makes the Go function f a function of the global object
// named name, which returns a promise: each call runs f on a goroutine of its
// own, and [VM.Await] settles the promise with what f returns.
//
// f is a func(ctx context.Context, args...) (R, error), or a func(ctx
// context.Context, args...) error, whose promise is fulfilled with
// undefined. Each argument is converted to the type of its parameter as
// [VM.RegisterFunc] converts it, during the call from javascript, on the
// goroutine that runs the VM, before f starts: f gets Go values and never
// the VM. A parameter or a result of
// type [Value] is an error. The result converts as the results of
// RegisterFunc do, inside Await, under the memory limit of the VM.
//
// A non-nil error rejects the promise with an Error, made as a [Builtin]
// makes it: an [*Error] by its Name, any other error a TypeError with the
// text of Error. An argument that does not convert, and too few or too many
// arguments, also reject it: the call itself throws nothing.
//
// ctx is canceled when f returns, when the VM closes, and when a stop (the
// eval timeout, Interrupt or running out of memory) ends a call into the
// VM: a stop drops every call in flight, and what f returns after it, or
// after Close, is dropped, a panic too, and its promise stays pending. A
// dropped call keeps its place among the 1,024, and its charge, until f
// returns. Await does not cancel a call otherwise: a call goes on when the
// Await that waits for it ends early with ctx done, and what it returns
// waits for the next Await, of whatever goroutine uses the VM then. A VM
// goes back to a pool with its calls in flight unless the program closes it.
//
// f must not use the VM, its Values included: it runs while the goroutine of
// the VM runs other calls. A use while Await waits panics as a call of
// another goroutine does, and the panic goes on from Await. A panic of f
// rejects its promise with an InternalError and goes on from the Await that
// applies it, as the panic of a RegisterFunc function goes on from the call
// into javascript.
//
// A VM runs at most 1,024 calls at once: past that, a call is rejected with a
// RangeError. A call in flight counts toward the memory limit of the VM, until
// Await applies it: 8 KiB, and for each argument its size in Go and the bytes
// of its string, JSON or BigInt, charged as it converts. The engine has that
// much less room meanwhile, and an argument that does not fit ends the script
// as out of memory before the next one converts.
//
// name is as for RegisterFunc. The length of the function is the number of
// parameters of f after ctx, a variadic one left out.
//
// By itself it gives javascript nothing outside the VM: javascript reaches
// only what f does.
func (m *VM) RegisterAsyncFunc(name string, f any) error {
	defer m.unclaim(m.hold())
	if err := m.usable(); err != nil {
		return err
	}
	err := m.registerFunc(name, f, func() (*goFunc, int32, error) { return newAsyncFunc(name, f) })
	if err == nil && m.intr.async.Load() == nil {
		ctx, cancel := context.WithCancel(context.Background())
		m.intr.async.Store(&asyncState{ctx: ctx, cancel: cancel, wake: make(chan struct{}, 1)})
	}
	return err
}

// newAsyncFunc returns the goFunc of f, a function, for RegisterAsyncFunc,
// and the length of its function.
func newAsyncFunc(name string, f any) (*goFunc, int32, error) {
	ft := reflect.TypeOf(f)
	if ft.NumIn() == 0 || ft.In(0) != contextType {
		return nil, 0, fmt.Errorf("async func %s: its first parameter must be a context.Context, which is canceled when the call ends, a stop drops it or the VM closes", name)
	}
	nout := ft.NumOut()
	if nout < 1 || nout > 2 || ft.Out(nout-1) != errorType {
		return nil, 0, fmt.Errorf("async func %s: it must return (R, error) or error", name)
	}
	info := &goFunc{name: name, fn: reflect.ValueOf(f), async: true, nout: nout}
	for i := 1; i < ft.NumIn(); i++ {
		t := ft.In(i)
		if ft.IsVariadic() && i == ft.NumIn()-1 {
			info.rest = t.Elem()
			t = info.rest
		} else {
			info.in = append(info.in, t)
		}
		if t == rvt {
			return nil, 0, fmt.Errorf("async func %s: a parameter of type Value, which f could use only after the call that passed it has ended: take a Go type", name)
		}
	}
	if nout == 2 {
		if ft.Out(0) == rvt {
			return nil, 0, fmt.Errorf("async func %s: a result of type Value, which f cannot make without the VM: return a Go value", name)
		}
		info.refs = holdsRefs(ft.Out(0))
	}
	info.min, info.max = len(info.in), len(info.in)
	if info.rest != nil {
		info.max = -1
	}
	return info, int32(len(info.in)), nil
}

// asyncState is what the async functions of a VM share with the goroutines
// of their calls. It stays after Close, for the calls still in flight and for
// Interrupt.
type asyncState struct {
	// ctx is the context of every call, which close cancels.
	ctx    context.Context
	cancel context.CancelFunc
	// wake has a token once a call finished or Interrupt was called since an
	// Await last looked.
	wake chan struct{}

	mu   sync.Mutex
	done []*asyncCall
	// ended are the calls a stop dropped whose functions returned since the
	// goroutine of the VM last gave back their places (reclaimAsync).
	ended  []*asyncCall
	closed bool
}

// asyncCall is a call of an async function in flight. The goroutine of the
// call sets out, p and returned, and hands the call over in finish: the
// goroutine of the VM reads them only after.
type asyncCall struct {
	info            *goFunc
	resolve, reject jsValue
	// bytes is what the call is charged toward the memory limit
	// (asyncBytes).
	bytes int64
	// prev and next link the calls not applied (VM.asyncHead), which only
	// the goroutine of the VM reads and writes.
	prev, next *asyncCall
	// cancel cancels the context of the call: the goroutine of the call
	// does as its function returns, and a stop before (dropAsyncCalls).
	cancel context.CancelFunc
	// dropped is set, under the mutex of asyncState, when a stop dropped the
	// call: finish then hands it over as ended, not done.
	dropped bool

	out      []reflect.Value
	p        any
	returned bool
}

// run calls the function of c with args, on the goroutine of the call.
func (s *asyncState) run(c *asyncCall, args []reflect.Value) {
	defer func() {
		c.p = recover()
		c.cancel()
		s.finish(c)
	}()
	c.out = c.info.fn.Call(args)
	c.returned = true
}

// finish queues c for the next Await, or among the calls whose places are to
// be given back when a stop dropped it, unless the VM closed.
func (s *asyncState) finish(c *asyncCall) {
	s.mu.Lock()
	switch {
	case s.closed:
	case c.dropped:
		s.ended = append(s.ended, c)
	default:
		s.done = append(s.done, c)
	}
	s.mu.Unlock()
	s.poke()
}

// poke wakes an Await that waits.
func (s *asyncState) poke() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

// next takes the call that finished first, nil for none.
func (s *asyncState) next() *asyncCall {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.done) == 0 {
		return nil
	}
	c := s.done[0]
	s.done[0] = nil
	s.done = s.done[1:]
	if len(s.done) == 0 {
		s.done = nil
	}
	return c
}

// close drops the calls that finished and those to come, and cancels the
// context of those in flight.
func (s *asyncState) close() {
	s.mu.Lock()
	s.closed = true
	s.done = nil
	s.ended = nil
	s.mu.Unlock()
	s.cancel()
}

// asyncCallBytes is what a call in flight is charged for its goroutine and
// its record, besides its arguments.
const asyncCallBytes = 8 << 10

// callAsync is a call of the async function of info from javascript. What
// goes wrong in it that a script could catch is the rejection of the promise
// it returns, as WebIDL makes it for a function that returns a promise.
//
// The call takes its place among the calls in flight before its arguments
// convert, as a conversion can run javascript that calls again, and gives it
// back when it does not start.
func (m *VM) callAsync(info *goFunc, argc int32, argv uintptr) jsValue {
	if m.asyncCalls+m.asyncDropped >= maxAsyncCalls {
		m.reclaimAsync()
	}
	if m.asyncCalls+m.asyncDropped >= maxAsyncCalls {
		m.jsThrowError(errorKindRange, fmt.Sprintf("calling %s: %d calls of async Go functions are in flight in this VM, the most it runs at once: wait for some to finish before starting more", info.name, maxAsyncCalls))
		return m.rejectedThrown()
	}
	m.asyncCalls++
	c := &asyncCall{info: info}
	// The javascript an argument runs as it converts may call a Go function
	// that panics, and the panic goes on through here: the call gives back
	// its place and its charge first. startAsync links c only at its end,
	// past anything that can panic, so c is never in the list here.
	defer func() {
		if p := recover(); p != nil {
			m.asyncCalls--
			m.uncharge(c.bytes)
			panic(p)
		}
	}()
	r := m.startAsync(c, argc, argv)
	if !isException(r) {
		return r
	}
	m.asyncCalls--
	m.uncharge(c.bytes)
	return m.rejectedThrown()
}

// startAsync converts the arguments of c, charging each as it converts
// (charge), and starts it. It returns its promise, or the exception it threw.
func (m *VM) startAsync(c *asyncCall, argc int32, argv uintptr) jsValue {
	info := c.info
	n := int(argc)
	if exc, ok := info.argCount(m, n); !ok {
		return exc
	}
	if !m.charge(c, asyncCallBytes+int64(n+1)*int64(unsafe.Sizeof(reflect.Value{}))) {
		return exception
	}
	// The first is the context.
	args := make([]reflect.Value, 1+n)
	for i := range n {
		a, d, ok := m.goArg(info, i, valueAt(argv+uintptr(i)*sizeofJsValue))
		if !ok {
			return exception
		}
		args[1+i] = a
		if !m.charge(c, int64(info.paramType(i).Size())+d) {
			return exception
		}
	}
	promise, resolve, reject, err := m.jsNewPromiseCapability()
	if err != nil || isException(promise) {
		m.goOutOfMemory()
		return exception
	}
	c.resolve, c.reject = resolve, reject
	c.next = m.asyncHead
	if c.next != nil {
		c.next.prev = c
	}
	m.asyncHead = c
	s := m.intr.async.Load()
	ctx, cancel := context.WithCancel(s.ctx)
	c.cancel = cancel
	args[0] = reflect.ValueOf(ctx)
	go s.run(c, args)
	return promise
}

// charge counts n bytes more for c, a call that is starting, toward the
// memory limit (asyncBytes). It is false, with out of memory pending, when
// they do not fit in the room left.
func (m *VM) charge(c *asyncCall, n int64) bool {
	if !m.roomFor(n) {
		return false
	}
	c.bytes += n
	m.asyncBytes += n
	m.keep.Hold(m.keep.Held())
	return true
}

// uncharge gives back n bytes of asyncBytes.
func (m *VM) uncharge(n int64) {
	if n != 0 {
		m.asyncBytes -= n
		m.keep.Hold(m.keep.Held())
	}
}

// holdHost returns the Hold of m.keep, which tells the engine what the host
// holds for m outside its heap, which its memory limit counts: kept, the
// block of m.keep, and asyncBytes, so that the engine has that much less
// room while calls are in flight. It is bound to the host of m as m is made:
// a Close that the OS refused the block at gives it back at the next Close,
// after the first cleared the state of m (asyncBytes is then 0).
func (m *VM) holdHost() func(kept uintptr) {
	h := m.h
	return func(kept uintptr) { h.Hold(kept + uintptr(m.asyncBytes)) }
}

// freeAsyncCalls frees the resolve and reject of the calls not applied, as m
// closes: what they return is dropped.
func (m *VM) freeAsyncCalls() {
	for c := m.asyncHead; c != nil; c = c.next {
		m.jsFreeValue(c.resolve)
		m.jsFreeValue(c.reject)
	}
	m.asyncHead = nil
}

// dropAsyncCalls drops every call not applied, as a stop ends the outermost
// call (endCall): the context of each is canceled, its resolve and reject are
// freed, so its promise stays pending, and what it returns is dropped, a
// panic too, as after Close. A call that returned already gives back its
// place and its charge now, and one that runs gives them back once its
// function returns (reclaimAsync), as the goroutine holds its arguments
// until then.
func (m *VM) dropAsyncCalls() {
	if m.asyncHead == nil {
		return
	}
	s := m.intr.async.Load()
	s.mu.Lock()
	for c := m.asyncHead; c != nil; c = c.next {
		c.dropped = true
	}
	s.ended = append(s.ended, s.done...)
	s.done = nil
	s.mu.Unlock()
	for c := m.asyncHead; c != nil; {
		next := c.next
		c.cancel()
		m.jsFreeValue(c.resolve)
		m.jsFreeValue(c.reject)
		c.resolve, c.reject, c.prev, c.next = undefined, undefined, nil, nil
		m.asyncCalls--
		m.asyncDropped++
		c = next
	}
	m.asyncHead = nil
	if m.asyncCalls != 0 {
		panic(fmt.Sprintf("beastjs: %d calls of async Go functions counted in flight after all were dropped", m.asyncCalls))
	}
	m.reclaimAsync()
}

// reclaimAsync gives back the places and the charge of the calls a stop
// dropped whose functions have returned, inside a call: the next outermost
// one (enterFor), the start of an async call when all places are taken, and
// Await. A result that holds references hands them back, as a result that
// is not applied does.
func (m *VM) reclaimAsync() {
	if m.asyncDropped == 0 {
		return
	}
	s := m.intr.async.Load()
	s.mu.Lock()
	ended := s.ended
	s.ended = nil
	s.mu.Unlock()
	for _, c := range ended {
		m.asyncDropped--
		m.uncharge(c.bytes)
		if c.returned && c.info.refs {
			m.dropResult(c.out[0])
		}
	}
}

// rejectedThrown returns a promise rejected with the exception pending, or
// the exception marker when it is uncatchable, to end the script.
func (m *VM) rejectedThrown() jsValue {
	if m.uncatchablePending() {
		return exception
	}
	return m.rejected(m.jsGetException())
}

// rejected returns a promise rejected with reason, which it takes.
func (m *VM) rejected(reason jsValue) jsValue {
	promise, resolve, reject, err := m.jsNewPromiseCapability()
	if err != nil || isException(promise) {
		m.jsFreeValue(reason)
		m.goOutOfMemory()
		return exception
	}
	defer m.jsFreeValue(resolve)
	defer m.jsFreeValue(reject)
	if !m.settle(reject, reason) {
		m.jsFreeValue(promise)
		return exception
	}
	return promise
}

// settle calls fn, the resolve or the reject of a promise, with v, which it
// takes. It is false, with the exception pending, when the call ran out of
// memory or was stopped: a resolve throws nothing else.
func (m *VM) settle(fn, v jsValue) bool {
	r, err := m.jsCall(fn, undefined, []jsValue{v})
	m.jsFreeValue(v)
	if err != nil {
		m.goOutOfMemory()
		return false
	}
	if r = m.settled(r); isException(r) {
		return false
	}
	m.jsFreeValue(r)
	return true
}

// Await runs the jobs of m and applies what its async Go functions return
// ([VM.RegisterAsyncFunc]), on the goroutine that calls it, until the promise
// v settles, and returns its value, which the caller frees. v stays the
// caller's. A value that is not a promise is returned as it is, and a
// rejection is the error, as [VM.Eval] gives an exception.
//
// When no job is left and v is still pending, Await waits for the next call
// in flight to finish, until ctx is done: it then returns ctx.Err(), wrapped,
// and the calls go on. When nothing is in flight either, v can never settle,
// and Await returns an error at once, which [ErrNeverSettles] matches. The results of calls apply one at a
// time, each followed by the jobs it queued, in the order the calls finished.
// Only Await applies them: Eval, Call and ExecutePendingJobs leave them for
// it.
//
// The eval timeout counts the time javascript runs inside Await, and not the
// wait. ctx bounds the wait. Interrupt ends both: javascript at its next
// poll, and a wait at once, with the same interrupted error, and as any stop
// it drops the calls in flight (see [VM.RegisterAsyncFunc]). The VM is good
// after any of these.
//
// Await is for the Go code that uses m, not for a Go function that
// javascript called: there it returns an error.
func (m *VM) Await(ctx context.Context, v Value) (r Value, err error) {
	if ctx == nil {
		return r, errAwaitNilCtx
	}
	if m.foreign(v) {
		return r, errForeignValue
	}
	if err = m.enter(); err != nil {
		return r, err
	}
	defer m.leave(&err)
	if m.entered != 1 {
		return r, errAwaitInCall
	}
	if v.vm == nil {
		return UndefinedValue, nil
	}
	x, err := m.await(dupValue(v.v), ctx)
	if err != nil {
		return r, err
	}
	return Value{vm: m, v: x}, nil
}

// nextResult applies the result of the call that finished first, inside
// Await, waiting for one while calls are in flight and ctx allows. It is
// false when nothing is in flight, and an error when ctx is done, at an
// Interrupt and when the result ends the call.
func (m *VM) nextResult(ctx context.Context) (bool, error) {
	s := m.intr.async.Load()
	if s == nil || m.asyncCalls == 0 {
		return false, nil
	}
	for {
		m.reclaimAsync()
		if c := s.next(); c != nil {
			m.endJob()
			return true, m.applyAsync(c)
		}
		if m.h.Interrupted() {
			return false, interruptedError()
		}
		if awaitWaitHook != nil {
			awaitWaitHook()
		}
		start := time.Now()
		select {
		case <-s.wake:
		case <-ctx.Done():
			m.h.Waited(time.Since(start))
			return false, fmt.Errorf("beastjs: Await: %w", ctx.Err())
		}
		m.h.Waited(time.Since(start))
	}
}

// interruptedError is the error of an Await that Interrupt ended while it
// waited, the one of an interrupted script.
func interruptedError() *Error {
	return &Error{engine: true, raw: "InternalError: interrupted", Name: "InternalError", Message: "interrupted",
		Uncatchable: true, Interrupted: true}
}

// applyAsync settles the promise of c, a call that finished, with what it
// returned. It returns the error that ends the Await: running out of memory
// or a stop while the result converts or settles, which leaves the promise
// pending. A panic of the function rejects the promise and goes on from
// here.
func (m *VM) applyAsync(c *asyncCall) error {
	m.asyncCalls--
	m.uncharge(c.bytes)
	if c.prev != nil {
		c.prev.next = c.next
	} else {
		m.asyncHead = c.next
	}
	if c.next != nil {
		c.next.prev = c.prev
	}
	defer m.jsFreeValue(c.resolve)
	defer m.jsFreeValue(c.reject)
	if !c.returned {
		msg := fmt.Sprintf("panic in Go function %s: %v", c.info.name, c.p)
		if c.p == nil {
			msg = fmt.Sprintf("Go function %s called runtime.Goexit", c.info.name)
		}
		m.jsThrowError(errorKindInternal, msg)
		err := m.rejectThrown(c.reject)
		if c.p != nil {
			// The panic goes on whatever the rejection met, such as no
			// memory left to make the error: the promise then stays pending.
			panic(c.p)
		}
		return err
	}
	if e := c.out[len(c.out)-1]; !e.IsNil() {
		if c.info.refs {
			// Before Error, which may panic: the references go first.
			m.dropResult(c.out[0])
		}
		m.throw(e.Interface().(error))
		return m.rejectThrown(c.reject)
	}
	v := undefined
	if c.info.nout == 2 {
		var err error
		if v, err = m.oneResult(c.info, c.out[:1]); err != nil {
			if e := (*Error)(nil); errors.As(err, &e) && e.Uncatchable {
				return err
			}
			m.throwType(fmt.Sprintf("%s: cannot convert value: %v", c.info.name, err))
			return m.rejectThrown(c.reject)
		}
	}
	if !m.settle(c.resolve, v) {
		return m.errFromException()
	}
	return nil
}

// rejectThrown calls reject with the exception pending, inside Await. An
// uncatchable one is the error that ends the Await.
func (m *VM) rejectThrown(reject jsValue) error {
	if m.uncatchablePending() || !m.settle(reject, m.jsGetException()) {
		return m.errFromException()
	}
	return nil
}
