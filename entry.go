// Copyright (c) 2026 The liustack/beastjs Authors.
// SPDX-License-Identifier: MIT
// Use of this source code is governed by the MIT license in LICENSE at the
// root of this repository.

//go:build (((linux && !android) || (darwin && !ios)) && (amd64 || arm64)) || (windows && (amd64 || arm64))

package beastjs // import "github.com/liustack/beastjs"

// Entering and leaving the C engine: the timeout and the context of a call,
// which the host's polls carry out (gohost), and the VM a panic through the
// engine's frames leaves broken.

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"sync/atomic"
	"time"

	"github.com/liustack/beastjs/internal/gohost"
)

// interrupter is the host of the VM, which stays in Go memory after Close,
// and the async functions of the VM once one is registered: what they share
// with the goroutines of their calls.
type interrupter struct {
	h     *gohost.VM
	async atomic.Pointer[asyncState]
}

// leaveHook, when set by a test, runs as the outermost call leaves, before
// it ends the call (endCall).
var leaveHook func()

// errNilCtx is the error of a method given a nil context.Context.
var errNilCtx = errors.New("beastjs: a nil context.Context: pass context.Background() or a context with a deadline")

// enterCtx is enter for a method of the program that takes the context of
// its call, ctx: the call stops once ctx is done, at its deadline if that
// comes before the eval timeout, and does not start when ctx is done
// already (enterFor).
func (m *VM) enterCtx(ctx context.Context) error {
	if ctx == nil {
		return errNilCtx
	}
	return m.enterFor(ctx, false)
}

// enter marks the start of a call into javascript, leave its end. Only the
// outermost call arms the eval timeout (the host does), and ends a wait of
// the engine's collections before large blocks that the last call left
// (jsStartCall), and gives back the places of the async calls a stop
// dropped whose functions returned since (reclaimAsync). A host function
// evaluating more javascript runs inside the budget of the call that got it
// there, and a stop asked meanwhile holds until the outermost call returns.
//
// leave takes the error the call returns, deferred as m.leave(&err): when a
// poll killed the script, the outermost leave sets it to the interrupted
// error, and the VM is broken.
//
// A panic or a Goexit that leaves the call went up through the engine's
// frames when a call into the engine that this level made did not return
// (inEngine): a fault in the engine at any address, a kill, an abort, or a
// panic of Go code the engine called. Each level marks the VM broken then, so
// that a Go function that called this one from javascript and recovers the
// panic finds it so (called). What the panic is does not matter. A panic of
// the Go code of this level between its calls into the engine, and that of a
// Go function called from javascript (repanic), went up through no frame of
// the engine and leave the VM as it is.
//
// enter is for a method the program calls: it panics when m is busy with a
// call of another goroutine (claim).
func (m *VM) enter() error {
	return m.enterFor(nil, false)
}

// enterFor is enter, with ctx, nil for none, as the context of the call,
// and with inner set, enter for the code of the package inside a call it
// runs (errorFrom), which enters again while m is busy. It claims m before
// it reads anything of it, so that a call of another goroutine, or a call
// during or after Close, reads nothing Close clears.
//
// A ctx that is done already ends the call before it enters the engine,
// with the error of a stop: an outermost call drops what a stop at its
// first poll would (stopUnentered), and a call inside another, from a Go
// function javascript called, also stops the outermost call, as a ctx that
// ends during the call does.
func (m *VM) enterFor(ctx context.Context, inner bool) error {
	from := m.claim(inner)
	if err, p := m.refusal(); err != nil || p != nil {
		m.unclaim(from)
		if p != nil {
			panic(p)
		}
		return err
	}
	if m.entered == 0 && m.sp != m.start {
		m.unclaim(from)
		panic("beastjs: the shadow stack of a VM that runs nothing is not empty")
	}
	if cause := m.h.EnterCall(m.timeout, ctx); cause != nil {
		// A ctx that ended already: no javascript runs.
		if m.entered != 0 {
			// The outermost call stops as when ctx ends during this call:
			// the uncatchable exception a poll throws is left pending for
			// when the Go function returns, whatever it does with the
			// error, so the script stops before its next statement.
			m.h.Stop(cause)
			if m.host != 0 {
				m.goStop()
			}
			m.unclaim(from)
			return stoppedError(cause)
		}
		return m.stopUnenteredFrom(from, cause)
	}
	m.entered++
	m.depth++
	if from != useBusy {
		m.claimAt, m.claimFrom = m.entered, from
	}
	if m.entered == 1 {
		m.jsStartCall()
		m.reclaimAsync()
	}
	return nil
}

// refusal is what a call into javascript finds of m, which it claimed:
// ErrClosed for a VM that is closed, ErrBroken for one a kill, a fault or a
// panic through the engine left good only for Close, and the panic for a
// VM that two goroutines used at once (takeBack).
func (m *VM) refusal() (err error, p any) {
	switch {
	case m.h == nil:
		return ErrClosed, nil
	case m.h.Broken():
		return ErrBroken, nil
	case m.overlap.Load() != nil:
		return nil, m.overlap.Load()
	}
	return nil, nil
}

// usable returns the error of a method on a VM that is closed, ErrClosed,
// or that a kill or a fault left good only for Close, ErrBroken. The method
// holds m (holdOpen).
func (m *VM) usable() error {
	switch {
	case m.h == nil:
		return ErrClosed
	case m.h.Broken():
		return ErrBroken
	}
	return nil
}

// holdOpen is hold for a method that returns an error, or that has an answer
// for a closed VM: it does not panic for a closed VM, which it does not
// claim, as Close cleared all a call reads. The method then finds m.h nil
// (usable).
func (m *VM) holdOpen() int32 {
	from := m.claim(false)
	if o := m.overlap.Load(); o != nil {
		m.unclaim(from)
		panic(o)
	}
	if m.h == nil {
		m.unclaim(from)
		// unclaim of useBusy puts back nothing.
		return useBusy
	}
	return from
}

// hold claims m for a method of the program that runs no javascript, as
// enter does for one that runs it, and returns the state unclaim puts back
// once the method is done: hold panics when another goroutine runs a call in
// m, for a VM that is closed, and for one two goroutines used at once
// (takeBack). Every exported method that reads or
// changes m holds it or enters it, or says why it need not, so that outer
// finds m held.
func (m *VM) hold() int32 {
	from := m.claim(false)
	if m.h == nil {
		m.unclaim(from)
		panic(closedPanic)
	}
	if o := m.overlap.Load(); o != nil {
		m.unclaim(from)
		panic(o)
	}
	return from
}

func (m *VM) leave(err *error) {
	// leave recovers only to tell a return from a panic: a panic goes on with
	// the same value.
	p := recover()
	if o := m.overlap.Load(); o != nil && p == any(o) {
		// Another goroutine runs a call in m (called): nothing here may touch
		// m, which is good only for Close.
		panic(p)
	}
	if leaveHook != nil && m.entered == 1 {
		leaveHook()
	}
	if m.entered == 1 && m.inEngine == 0 && !m.h.Broken() {
		if q := m.endCall(p == nil && isStop(*err)); p == nil {
			p = q
		}
	}
	claimed := m.entered == m.claimAt
	m.depth--
	m.entered--
	m.h.Leave()
	if m.inEngine != 0 {
		m.h.MarkBroken()
	}
	switch {
	case p == nil:
		// The panic of a Go function javascript called goes on here
		// (repanic).
		p, m.panicked = m.panicked, nil
	case m.entered == 0:
		m.panicked = nil
		switch {
		case p == gohost.ErrKilled:
			*err = m.killedError()
			p = nil
		case m.h.Broken() && isFault(p):
			*err = &faultError{p}
			p = nil
		}
	}
	// m goes back to the state the call found it in last, once nothing of
	// the call touches m any more.
	if claimed {
		m.claimAt = 0
		m.unclaim(m.claimFrom)
	}
	if p != nil {
		panic(p)
	}
}

// endCall ends the job of the outermost call as control comes back to Go
// (ClearKeptObjects in the specification), so that a VM used for many calls,
// as a pool of VMs uses one for many renders, keeps no target of a WeakRef
// from one call to the next. It runs inside the entry of the call, which the
// polls of the call count, and returns the panic that left it: gohost.ErrKilled from
// a poll past the grace after a stop, or a fault, which leaves a call into
// the engine open (inEngine), so that leave ends the call all the same.
//
// A call that a stop ended (stop) leaves nothing to the next one: the jobs
// it queued and the calls of async Go functions in flight are dropped, the
// async context goes back to the one it started with, and the rejections
// kept since it started are forgotten (jsStopCall, dropAsyncCalls). The
// state of javascript stays as the stop left it: a finally that did not run
// did not run (docs/reference/api.md).
func (m *VM) endCall(stop bool) (p any) {
	defer func() { p = recover() }()
	if stop {
		m.jsStopCall()
		m.dropAsyncCalls()
	}
	m.jsClearKeptObjects()
	m.keep.Idle(keepIdle)
	return nil
}

// stopUnentered ends an outermost call whose ctx ended before it entered
// the engine as a stop at its first poll would, and returns the error of
// that stop: no javascript runs, and the call leaves nothing of the async
// work queued before it to the next call (endCall). Which of the two a call
// meets depends only on when its ctx ended, so it must not change what the
// VM keeps. It runs in an entry of its own (outer), with m claimed. A fault
// in it is the error of the call, and the VM is good only for Close.
func (m *VM) stopUnentered(cause error) (err error) {
	defer func() {
		if p := recover(); p != nil {
			if m.h == nil || !m.h.Broken() || !isFault(p) {
				panic(p)
			}
			err = &faultError{p}
		}
	}()
	m.outer(func() {
		m.jsStartCall()
		m.reclaimAsync()
		if p := m.endCall(true); p != nil {
			panic(p)
		}
	})
	return stoppedError(cause)
}

// stopUnenteredFrom is stopUnentered for enterFor, which claimed m from
// from: m goes back to it however stopUnentered ends. A function of its own
// keeps the defer off the path of a call that enters.
func (m *VM) stopUnenteredFrom(from int32, cause error) error {
	defer m.unclaim(from)
	return m.stopUnentered(cause)
}

// ctxEnded returns why ctx ended: its Err once it is done, and
// context.DeadlineExceeded once its deadline passed, which a call may see
// before the timer of ctx makes it done. It is nil while ctx goes on.
func ctxEnded(ctx context.Context) error {
	if done := ctx.Done(); done != nil {
		select {
		case <-done:
			return ctx.Err()
		default:
		}
	}
	if dl, ok := ctx.Deadline(); ok && !time.Now().Before(dl) {
		return context.DeadlineExceeded
	}
	return nil
}

// isFault reports whether p, a panic that went up through the frames of the
// engine, is a fault of the engine: a memory fault (SetPanicOnFault), an
// abort, or another runtime error. The outermost call returns it as an
// error that matches ErrBroken (faultError). Any other panic, such as that
// of the clock of SetClock, goes on.
func isFault(p any) bool {
	if _, ok := p.(runtime.Error); ok {
		return true
	}
	return p == gohost.ErrAbort
}

// faultError is the error of a call the engine faulted in: the VM is good
// only for Close. It unwraps to the panic when that is an error.
type faultError struct{ p any }

func (e *faultError) Error() string {
	return fmt.Sprintf("beastjs: the engine failed, and the VM is good only for Close: %v", e.p)
}

func (e *faultError) Is(target error) bool { return target == ErrBroken }

func (e *faultError) Unwrap() error {
	err, _ := e.p.(error)
	return err
}

// isStop reports whether err, the error a call returns, is that of a stop
// that is not a kill: the eval timeout, the context of the call or running
// out of memory.
func isStop(err error) bool {
	if err == nil {
		// e escapes to errors.As, so it is made only for a call that failed.
		return false
	}
	var e *Error
	return errors.As(err, &e) && e.uncatchable && !e.killed && (e.interrupted || e.oom)
}

// stoppedError is the error of a call that a stop ended, the one of an
// interrupted script, with cause as what else it matches (Error.Is):
// context.DeadlineExceeded for the eval timeout or the deadline of the
// context, the Err of a context that ended.
func stoppedError(cause error) *Error {
	return &Error{engine: true, raw: "InternalError: interrupted", Name: "InternalError", Message: "interrupted",
		uncatchable: true, interrupted: true, cause: cause}
}

// killedError is the error of a call whose script a poll killed.
func (m *VM) killedError() *Error {
	e := stoppedError(m.h.Cause())
	e.killed = true
	return e
}

// outer runs f, which calls into the engine and runs no script, inside an
// entry of the host: a poll in it never kills, and a memory fault in it is a
// panic. A call that can run a script (a getter, a setter, a proxy trap,
// toString or toJSON) is not for outer: its method uses enter and leave, so
// that the eval timeout applies. A panic or a Goexit that leaves f went through the engine's frames,
// and the VM is broken.
//
// The exported method that gets here holds m (hold, or Close): outer finds
// it busy and claims nothing more. Code of the package that holds nothing,
// such as a test, is claimed here.
func (m *VM) outer(f func()) {
	from := m.claim(true)
	if err, p := m.refusal(); p != nil || err != nil {
		m.unclaim(from)
		if p == nil {
			// A VM a kill left takes only the reads of killedReads.
			p = brokenPanic
			if err == ErrClosed {
				p = closedPanic
			}
		}
		panic(p)
	}
	if m.sp != m.start {
		m.unclaim(from)
		panic("beastjs: the shadow stack of a VM that runs nothing is not empty")
	}
	m.h.Enter()
	m.entered++
	ok := false
	defer func() {
		m.entered--
		m.h.Leave()
		if !ok {
			m.h.MarkBroken()
		}
		m.unclaim(from)
	}()
	f()
	ok = true
}

// The states of VM.use: who may call into m now.
const (
	// useIdle: no call runs in m, and the program may make one.
	useIdle int32 = iota
	// useBusy: a call runs in m, in the engine or in the Go code of the
	// package, and no other may start.
	useBusy
	// useLent: javascript called a Go function, which may call m again
	// (callBuiltin, callGo).
	useLent
)

// concurrentPanic is what a call panics with when it finds m busy with the
// call of another goroutine.
const concurrentPanic = "beastjs: two goroutines used one VM at the same time: a VM runs one call at a time, so give each goroutine a VM of its own, or pass VMs between goroutines through a pool"

// claim takes m for a call of the program, before the call reads a field of
// m that a call changes, and returns the state it found, which unclaim puts back once
// the call ends. A call finds m busy only when another goroutine runs a call
// in it, which claim stops with a panic, before anything of m changes: the
// call that runs goes on. The code of the package inside a call (inner)
// enters m again while it is busy, and claims nothing.
//
// What claim cannot tell from a call of the Go function that javascript
// called is the call of another goroutine while that function runs
// (useLent): there is no goroutine identity to tell them by. Such a call runs
// as a call of the function would, and what happens then is undefined:
// nothing promises it is caught. The checks that are left catch some orders
// and promise no more. A call the Go function makes while the other runs
// panics as above. When the function returns to javascript (called), or a
// MarshalJSON ends (lend), while the other call runs, takeBack finds m busy,
// marks m overlapped and panics, and m takes only Close from then on. Other
// orders slip through: two levels of Go functions share one useLent, the
// result of a Go function is converted before takeBack, and the frees
// deferred above an overlap panic run while the other call may still be in
// the engine.
func (m *VM) claim(inner bool) int32 {
	s := m.use.Load()
	if s == useBusy {
		if inner {
			return useBusy
		}
		panic(concurrentPanic)
	}
	if !m.use.CompareAndSwap(s, useBusy) {
		panic(concurrentPanic)
	}
	return s
}

// unclaim puts back the state claim found.
func (m *VM) unclaim(from int32) {
	if from != useBusy {
		m.use.Store(from)
	}
}

const (
	// framesLeftPanic is what a call from javascript panics with when the
	// Go function it called returned after a panic went up through the
	// engine below it: the frames of the engine it left are gone.
	framesLeftPanic = "beastjs: a Go function recovered a panic that went up through the engine"
	// brokenPanic is what a call into javascript panics with after a Go
	// panic went up through the engine.
	brokenPanic = "beastjs: a Go panic went up through the engine of this VM, which is good only for Close"
	// overlapMessage is the message of the overlapError of a VM.
	overlapMessage = "beastjs: two goroutines used one VM at the same time: another goroutine called the VM while a Go function that javascript called ran on it, and the VM is good only for Close"
	// closedPanic is what a method of a closed VM panics with.
	closedPanic = "beastjs: a call of a closed VM"
)

// overlapError is what a Go function that javascript called panics with when
// it ends while another goroutine runs a call in m (takeBack), and what every
// method but Close panics with after. Each VM makes its own, so that leave
// tells it by identity from a panic of the program, which may have caught
// the one of another VM and panic with it again.
type overlapError struct {
	// A byte, so that each is a pointer of its own: values of size zero
	// may share one address.
	_ byte
}

func (*overlapError) Error() string { return overlapMessage }
