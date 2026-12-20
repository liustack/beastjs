// Copyright (c) 2026 The liustack/beastjs Authors.
// SPDX-License-Identifier: MIT
// Use of this source code is governed by the MIT license in LICENSE at the
// root of this repository.

package beastjs // import "github.com/liustack/beastjs"

// What a stop that is no kill (the eval timeout, Interrupt, running out of
// memory) leaves for the next call of the VM: nothing of the host. The jobs
// the stopped call queued are dropped, the calls of async Go functions in
// flight are canceled and give back their places, the async context goes
// back to the one the call started with, and the rejections it kept are
// forgotten (endCall in entry.go). What javascript itself was left with, a
// finally that did not run, stays (docs/reference/api.md).

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// durableVM is a VM with stopNow, a function that asks the VM to stop at
// its next poll, as Interrupt from another goroutine would, at a place of
// the script.
func durableVM(t *testing.T) *VM {
	t.Helper()
	m := newTestVM(t)
	if err := m.SetGlobal("stopNow", func() { m.interrupt() }); err != nil {
		t.Fatal(err)
	}
	durableEval(t, m, `function spin() { for (;;) {} }`)
	return m
}

func durableEval(t *testing.T, m *VM, src string) any {
	t.Helper()
	v, err := m.Eval(bg, src)
	if err != nil {
		t.Fatalf("%.80s: %v", src, err)
	}
	return v
}

// wantStop fails t unless err is that of a stop that is no kill.
func wantStop(t *testing.T, err error) {
	t.Helper()
	var e *Error
	if !errors.As(err, &e) || !e.uncatchable || !(e.interrupted || e.oom) || errors.Is(err, ErrBroken) {
		t.Fatalf("got %v, want the error of a stop", err)
	}
}

// wantNoJobs fails t when a job is left in m.
func wantNoJobs(t *testing.T, m *VM) {
	t.Helper()
	if n, err := m.runPending(bg); n != 0 || err != nil {
		t.Fatalf("after the stop RunUntilIdle ran %d jobs (%v), want none", n, err)
	}
}

// TestDurableStaleJobs: a stop in RunUntilIdle drops the jobs of the
// stopped work that are still queued, also those of an earlier call, so the
// next call runs only its own: the stopped async functions never finish.
func TestDurableStaleJobs(t *testing.T) {
	m := durableVM(t)
	durableEval(t, m, `globalThis.log = [];
function start(id, stopAt) {
  for (let k = 0; k < 4; k++) (async () => {
    for (let i = 0; i < 200; i++) { await null; if (k === 1 && i === stopAt) stopNow() }
    log.push(id + '.' + k)
  })()
}`)
	durableEval(t, m, `start('early', -1)`)
	durableEval(t, m, `start('A', 100)`)
	err := m.RunUntilIdle(bg)
	wantStop(t, err)
	wantNoJobs(t, m)
	durableEval(t, m, `start('B', -1)`)
	if n, err := m.runPending(bg); err != nil || n == 0 {
		t.Fatalf("run B: %d jobs, %v", n, err)
	}
	if got := durableEval(t, m, `log.join()`); got != "B.0,B.1,B.2,B.3" {
		t.Fatalf("log %q, want only the async functions of run B", got)
	}
}

// TestDurablePromiseWork: a stop in a then chain or among the combinators
// drops the rest of the work: what the work would have set stays unset, and
// the work run again gives what it gives on a VM that never stopped.
func TestDurablePromiseWork(t *testing.T) {
	for _, c := range []struct{ name, setup, run string }{
		{"then chain", ``,
			`globalThis.__out = 'pending'; (function () { let p = Promise.resolve(0); for (let i = 0; i < 3000; i++) p = p.then(v => { if (i === stop) stopNow(); return v + i }); p.then(v => { __out = 'ok:' + v }) })()`},
		{"combinators", `async function step(i) { await null; if (i === stop) stopNow(); let s = 0; for (let k = 0; k < 100; k++) s += k * i; return s }`,
			`globalThis.__out = 'pending';
Promise.all(Array.from({ length: 300 }, (_, i) => step(i)))
  .then(a => Promise.allSettled(a.map(x => Promise.resolve(x))))
  .then(r => Promise.race(r.map(x => Promise.resolve(x.value))))
  .then(v => Promise.any([v]).then(w => { __out = 'ok:' + w }))`},
	} {
		t.Run(c.name, func(t *testing.T) {
			run := func(m *VM, stop int) (string, error) {
				if _, err := m.Eval(bg, fmt.Sprintf("globalThis.stop = %d; %s; 0", stop, c.run)); err != nil {
					return "", err
				}
				if err := m.RunUntilIdle(bg); err != nil {
					return "", err
				}
				v, err := m.Eval(bg, `__out`)
				return fmt.Sprint(v), err
			}
			ref := durableVM(t)
			durableEval(t, ref, c.setup+`;0`)
			want, err := run(ref, -1)
			if err != nil || !strings.HasPrefix(want, "ok:") {
				t.Fatalf("reference: %q %v", want, err)
			}
			for _, stop := range []int{1, 150, 299} {
				m := durableVM(t)
				durableEval(t, m, c.setup+`;0`)
				_, err := run(m, stop)
				wantStop(t, err)
				wantNoJobs(t, m)
				if got := durableEval(t, m, `__out`); got != "pending" {
					t.Fatalf("stop at %d: the dropped work set %q", stop, got)
				}
				for range 2 {
					if got, err := run(m, -1); got != want || err != nil {
						t.Fatalf("stop at %d: then %q %v, want %q", stop, got, err, want)
					}
				}
			}
		})
	}
}

// TestDurableNoStopKeepsJobs: a call that ends with an error a script threw,
// or that returns, leaves its jobs for RunUntilIdle, as before.
func TestDurableNoStopKeepsJobs(t *testing.T) {
	m := durableVM(t)
	if _, err := m.Eval(bg, `Promise.resolve().then(() => globalThis.ran = 1); throw new Error('thrown')`); err == nil {
		t.Fatal("no error")
	}
	if n, err := m.runPending(bg); n != 1 || err != nil {
		t.Fatalf("RunUntilIdle after a throw: %d, %v, want the job", n, err)
	}
}

// TestDurableOutOfMemory: running out of memory is a stop as the end of the
// context of the call is: the jobs queued are dropped.
func TestDurableOutOfMemory(t *testing.T) {
	m := durableVM(t)
	m.GC(bg, FullGC)
	durableEval(t, m, `globalThis.ran = 0; for (let i = 0; i < 10; i++) Promise.resolve().then(() => ran++); 0`)
	m.setMemoryLimit(m.MemorySize() + 4<<20)
	_, err := m.Eval(bg, `Promise.resolve().then(() => ran++); const a = []; for (;;) a.push({ x: [1, 2, 3] })`)
	m.setMemoryLimit(DefaultMemoryLimit)
	wantStop(t, err)
	wantNoJobs(t, m)
	if got := durableEval(t, m, `ran`); got != 0.0 {
		t.Fatalf("%v jobs of the call ran", got)
	}
}

// TestDurableAsyncContext: a stop that skips the finally which put back the
// async context, as AsyncLocalStorage.run does, leaves the VM with the context
// the call started with, none or the one a call before set, and the store of
// the stopped call is not kept.
func TestDurableAsyncContext(t *testing.T) {
	m := durableVM(t)
	g := m.GlobalObject()
	defer g.Free()
	getB, setB := AsyncContextBuiltins()
	for name, b := range map[string]*Builtin{"getCtx": getB, "setCtx": setB} {
		f, err := m.builtinValue(b)
		if err != nil {
			t.Fatal(err)
		}
		if err := g.Set(name, f); err != nil {
			t.Fatal(err)
		}
		f.Free()
	}
	durableEval(t, m, `function run(store, f) { const prev = getCtx(); setCtx(store); try { return f() } finally { setCtx(prev) } }
function name() { return String(getCtx()?.name) }`)
	for _, outer := range []string{"undefined", "({ name: 'outer' })"} {
		durableEval(t, m, `setCtx(`+outer+`); globalThis.seen = []; 0`)
		want := durableEval(t, m, `name()`)
		_, err := m.Eval(bg, `globalThis.wr = new WeakRef(globalThis.store = { name: 'stopped', big: new Array(100000).fill(7) });
run(store, () => { Promise.resolve().then(() => seen.push(name())); stopNow(); spin() })`)
		wantStop(t, err)
		durableEval(t, m, `delete globalThis.store`)
		if got := durableEval(t, m, `name()`); got != want {
			t.Fatalf("outer %s: the context after the stop is %v, want %v", outer, got, want)
		}
		durableEval(t, m, `Promise.resolve().then(() => seen.push(name())); 0`)
		m.runPending(bg)
		if got := durableEval(t, m, `seen.join()`); got != want {
			t.Fatalf("outer %s: reactions saw %v, want %v", outer, got, want)
		}
		m.GC(bg, FullGC)
		if got := durableEval(t, m, `typeof wr.deref()`); got != "undefined" {
			t.Fatalf("outer %s: the store of the stopped call is kept (%v)", outer, got)
		}
	}
}

// TestDurableRejections: the rejections the stopped call kept, those a
// handler of the call would have taken too, are forgotten and not counted as
// dropped, and those kept before it stay.
func TestDurableRejections(t *testing.T) {
	m := durableVM(t)
	if err := m.trackRejections(100); err != nil {
		t.Fatal(err)
	}
	durableEval(t, m, `Promise.reject(new Error('before')); 0`)
	_, err := m.Eval(bg, `globalThis.p = Promise.reject(new Error('handled later')); Promise.reject(new Error('stopped')); stopNow(); spin(); p.catch(() => {})`)
	wantStop(t, err)
	durableEval(t, m, `Promise.reject(new Error('next')); 0`)
	rs, dropped, err := m.UnhandledRejections()
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, r := range rs {
		got = append(got, r.Message)
	}
	if strings.Join(got, ",") != "before,next" || dropped != 0 {
		t.Fatalf("rejections %v, dropped %d, want before,next and none dropped", got, dropped)
	}
}

// TestDurableAsyncFuncs: a stop cancels the context of every call of an
// async Go function in flight and drops it: the reactions of its promise
// never run, a function that returns gives its place back with no Await, one
// that ignores its context keeps its place until it returns, and an Await of
// the promise of a dropped call ends at once.
func TestDurableAsyncFuncs(t *testing.T) {
	m := durableVM(t)
	gate := make(chan struct{})
	var canceled, ended, deafEnded atomic.Int32
	if err := m.SetGlobal("wait", Async(func(ctx context.Context, n int) (int, error) {
		defer ended.Add(1)
		select {
		case <-gate:
		case <-ctx.Done():
			canceled.Add(1)
			return 0, ctx.Err()
		}
		return n, nil
	})); err != nil {
		t.Fatal(err)
	}
	if err := m.SetGlobal("deaf", Async(func(ctx context.Context) (string, error) {
		defer deafEnded.Add(1)
		<-gate
		return "deaf", nil
	})); err != nil {
		t.Fatal(err)
	}
	old, err := m.EvalValue(bg, `globalThis.log = []; wait(-1).then(v => log.push('earlier ' + v))`)
	if err != nil {
		t.Fatal(err)
	}
	defer old.Free()
	_, err = m.Eval(bg, `for (let i = 0; i < 1000; i++) wait(i).then(v => log.push('old ' + v)); for (let i = 0; i < 23; i++) deaf(); stopNow(); spin()`)
	wantStop(t, err)
	if m.asyncCalls != 0 {
		t.Fatalf("%d calls counted as in flight after the stop", m.asyncCalls)
	}
	// A function counts its end before the goroutine that ran it hands the
	// call back (asyncState.finish): the places are read, through a call
	// that gives back those of the calls handed back, until only the 23 hold
	// theirs.
	deadline := time.Now().Add(10 * time.Second)
	for {
		durableEval(t, m, `0`)
		if m.asyncDropped == 23 || time.Now().After(deadline) {
			break
		}
		time.Sleep(time.Millisecond)
	}
	if canceled.Load() != 1001 {
		t.Fatalf("the stop canceled %d contexts, want 1001", canceled.Load())
	}
	// The 1001 gave their places back, the 23 that do not look at their
	// context hold theirs.
	if _, err := m.Eval(bg, `for (let i = 0; i < 1001; i++) wait(-2); 0`); err != nil {
		t.Fatal(err)
	}
	r, err := m.EvalValue(bg, `wait(-4).catch(e => e instanceof RangeError)`)
	if err != nil {
		t.Fatal(err)
	}
	b, err := m.Await(context.Background(), r)
	r.Free()
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := b.Any(); got != true {
		t.Fatalf("a call past the 1,024 gave %v, want a RangeError", got)
	}
	b.Free()
	// Ending the second stop drops the 1001, and once the 23 return their
	// places come back too, with no Await.
	if _, err := m.Eval(bg, `stopNow(); spin()`); err == nil {
		t.Fatal("no stop")
	}
	close(gate)
	// The same, until no place is held.
	deadline = time.Now().Add(10 * time.Second)
	for {
		durableEval(t, m, `0`)
		if m.asyncCalls == 0 && m.asyncDropped == 0 && m.asyncBytes == 0 || time.Now().After(deadline) {
			break
		}
		time.Sleep(time.Millisecond)
	}
	if ended.Load() != 2002 || deafEnded.Load() != 23 {
		t.Fatalf("%d calls of wait and %d of deaf ended, want 2002 and 23", ended.Load(), deafEnded.Load())
	}
	if m.asyncCalls != 0 || m.asyncDropped != 0 || m.asyncBytes != 0 {
		t.Fatalf("after the calls ended: %d in flight, %d dropped, %d bytes charged", m.asyncCalls, m.asyncDropped, m.asyncBytes)
	}
	if _, err := m.Await(context.Background(), old); !errors.Is(err, ErrNeverSettles) {
		t.Fatalf("Await of a dropped call: %v, want ErrNeverSettles", err)
	}
	p, err := m.EvalValue(bg, `(async () => 'new:' + await wait(7))()`)
	if err != nil {
		t.Fatal(err)
	}
	v, err := m.Await(context.Background(), p)
	p.Free()
	if err != nil {
		t.Fatal(err)
	}
	if s, _ := v.Any(); s != "new:7" {
		t.Fatalf("a call after the stop: %v", s)
	}
	v.Free()
	if got := durableEval(t, m, `log.join()`); got != "" {
		t.Fatalf("reactions of dropped calls ran: %.80v", got)
	}
}

// TestDurableAwaitStopped: Interrupt while Await waits ends it, and drops
// the call it waited for: the call's context is canceled, its reaction never
// runs, and an Await of its promise ends at once.
func TestDurableAwaitStopped(t *testing.T) {
	m := durableVM(t)
	gate := make(chan struct{})
	defer close(gate)
	done := make(chan struct{})
	if err := m.SetGlobal("wait", Async(func(ctx context.Context) (string, error) {
		defer close(done)
		select {
		case <-gate:
		case <-ctx.Done():
			return "", ctx.Err()
		}
		return "late", nil
	})); err != nil {
		t.Fatal(err)
	}
	p, err := m.EvalValue(bg, `globalThis.got = []; wait().then(v => got.push(v))`)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Free()
	go func() { time.Sleep(10 * time.Millisecond); m.interrupt() }()
	_, err = m.Await(context.Background(), p)
	wantStop(t, err)
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("the stop did not cancel the context of the call")
	}
	start := time.Now()
	if _, err := m.Await(context.Background(), p); !errors.Is(err, ErrNeverSettles) {
		t.Fatalf("Await of the dropped call: %v, want ErrNeverSettles", err)
	}
	if d := time.Since(start); d > time.Second {
		t.Fatalf("Await of the dropped call took %v", d)
	}
	if got := durableEval(t, m, `got.join()`); got != "" {
		t.Fatalf("the reaction of the dropped call ran: %v", got)
	}
}

// TestDurableErrorFromValue: a stop in the javascript ErrorFromValue runs to
// read a value, called at the top level, ends an outermost call as Eval
// does: the jobs that javascript queued are dropped.
func TestDurableErrorFromValue(t *testing.T) {
	m := durableVM(t)
	v, err := m.EvalValue(bg, `globalThis.log = []; ({ toString() { Promise.resolve().then(() => log.push('getter')); stopNow(); spin() } })`)
	if err != nil {
		t.Fatal(err)
	}
	defer v.Free()
	wantStop(t, ErrorFromValue(v))
	wantNoJobs(t, m)
	if got := durableEval(t, m, `log.join()`); got != "" {
		t.Fatalf("a job of the stopped read ran: %v", got)
	}
}

// TestDurableRejectionsPastMax: the rejections of the stopped call that m had
// no room for were counted as dropped as they came, and stay counted, while
// the one it kept is forgotten.
func TestDurableRejectionsPastMax(t *testing.T) {
	m := durableVM(t)
	if err := m.trackRejections(1); err != nil {
		t.Fatal(err)
	}
	_, err := m.Eval(bg, `Promise.reject(1); Promise.reject(2); Promise.reject(3); stopNow(); spin()`)
	wantStop(t, err)
	rs, dropped, err := m.UnhandledRejections()
	if err != nil {
		t.Fatal(err)
	}
	if len(rs) != 0 || dropped != 2 {
		t.Fatalf("%d rejections and %d dropped, want none and 2", len(rs), dropped)
	}
}

// TestDurableNestedStop: a stop in an Eval of a Go function, inside a call,
// ends the outermost call too, and only that drops the jobs and the async
// calls, of both.
func TestDurableNestedStop(t *testing.T) {
	m := durableVM(t)
	mustAsync(t, m, "wait", func(ctx context.Context) (int, error) { <-ctx.Done(); return 0, nil })
	inFlight := -1
	if err := m.SetGlobal("inner", func() error {
		_, err := m.Eval(bg, `Promise.resolve().then(() => log.push('inner')); stopNow(); spin()`)
		inFlight = m.asyncCalls
		return err
	}); err != nil {
		t.Fatal(err)
	}
	_, err := m.Eval(bg, `globalThis.log = []; Promise.resolve().then(() => log.push('outer')); wait(); inner(); log.push('after')`)
	wantStop(t, err)
	if inFlight != 1 {
		t.Fatalf("after the inner stop %d async calls in flight, want 1 until the outermost call ends", inFlight)
	}
	waitDropped(t, m)
	wantNoJobs(t, m)
	if got := durableEval(t, m, `log.join()`); got != "" {
		t.Fatalf("log %v, want nothing", got)
	}
}

// TestDurablePanicKeepsJobs: the panic of a Go function is no stop: the jobs
// of the call stay for RunUntilIdle.
func TestDurablePanicKeepsJobs(t *testing.T) {
	m := durableVM(t)
	if err := m.SetGlobal("boom", func() { panic("boom") }); err != nil {
		t.Fatal(err)
	}
	func() {
		defer func() {
			if p := recover(); p != "boom" {
				t.Fatalf("recovered %v, want boom", p)
			}
		}()
		m.Eval(bg, `Promise.resolve().then(() => globalThis.ran = 1); boom()`)
	}()
	if n, err := m.runPending(bg); n != 1 || err != nil {
		t.Fatalf("after the panic: %d jobs ran (%v), want 1", n, err)
	}
}

// TestDurableAsyncArgPanic: a Go function that panics while the argument of
// an async call converts leaves the call counted nowhere, so a later stop
// with calls in flight drops them all and gives every place back.
func TestDurableAsyncArgPanic(t *testing.T) {
	m := durableVM(t)
	if err := m.SetGlobal("boom", func() { panic("boom") }); err != nil {
		t.Fatal(err)
	}
	mustAsync(t, m, "af", func(ctx context.Context, x any) (int, error) { return 1, nil })
	mustAsync(t, m, "wait", func(ctx context.Context) (int, error) { <-ctx.Done(); return 0, nil })
	func() {
		defer func() {
			if p := recover(); p != "boom" {
				t.Fatalf("recovered %v, want boom", p)
			}
		}()
		m.Eval(bg, `wait(); af({ toJSON() { boom() } })`)
	}()
	inList := 0
	for c := m.asyncHead; c != nil; c = c.next {
		inList++
	}
	if m.asyncCalls != inList {
		t.Fatalf("%d calls counted in flight, %d in the list", m.asyncCalls, inList)
	}
	_, err := m.Eval(bg, `wait(); stopNow(); spin()`)
	wantStop(t, err)
	waitDropped(t, m)
}

// TestDurableCloseAfterStop: Close right after stops, while the dropped
// calls still return on their goroutines.
func TestDurableCloseAfterStop(t *testing.T) {
	for range 20 {
		m, err := NewVM(nil)
		if err != nil {
			t.Fatal(err)
		}
		if err := m.SetGlobal("stopNow", func() { m.interrupt() }); err != nil {
			t.Fatal(err)
		}
		if err := m.SetGlobal("w", Async(func(ctx context.Context, s string) (string, error) {
			<-ctx.Done()
			return s + "x", nil
		})); err != nil {
			t.Fatal(err)
		}
		for range 3 {
			_, err := m.Eval(bg, `for (let i = 0; i < 300; i++) w('a'.repeat(100)); stopNow(); for (;;) {}`)
			wantStop(t, err)
		}
		if err := m.Close(); err != nil {
			t.Fatal(err)
		}
	}
}
