// Copyright (c) 2026 The liustack/beastjs Authors.
// SPDX-License-Identifier: MIT
// Use of this source code is governed by the MIT license in LICENSE at the
// root of this repository.

package beastjs // import "github.com/liustack/beastjs"

// The context of a call: a call stops once it ends, at its deadline when
// that comes before the eval timeout, and runs nothing when it is done
// already. A context that ends after its call returned touches no later
// call, which is what a pool needs: the context of a render canceled late
// must not stop the next render on the VM.

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

// wantCause fails t unless err is the error of a stop that matches cause.
func wantCause(t *testing.T, what string, err, cause error) {
	t.Helper()
	var e *Error
	if !errors.As(err, &e) || !e.interrupted || !e.uncatchable || !errors.Is(err, cause) {
		t.Fatalf("%s: got %v, want the error of a stop that matches %v", what, err, cause)
	}
	for _, other := range []error{context.Canceled, context.DeadlineExceeded} {
		if other != cause && errors.Is(err, other) {
			t.Fatalf("%s: the error matches %v, want only %v", what, other, cause)
		}
	}
}

// canceledCtx is a context that is done already.
func canceledCtx() context.Context {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	return ctx
}

// With its context done already, each method that runs javascript runs
// nothing and returns the error of a stop, which leaves what a stop at the
// first poll of the call would: none of the async work queued before it.
// Which of the two a canceled render meets depends only on when the cancel
// came, so a pool that keeps a VM after a stop finds the same VM either way.
func TestCtxDoneBeforeCall(t *testing.T) {
	m := newTestVM(t)
	if _, err := m.Eval(bg, `globalThis.ran = 0; globalThis.jobs = 0; function f() { ran++ }`, EvalGlobal); err != nil {
		t.Fatal(err)
	}
	f, err := m.EvalValue(bg, `f`, EvalGlobal)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Free()
	code, err := m.Compile(bg, `ran++`, EvalGlobal)
	if err != nil {
		t.Fatal(err)
	}
	shared, err := NewSharedBytecode(code)
	if err != nil {
		t.Fatal(err)
	}
	defer shared.Close()
	done := canceledCtx()
	for name, call := range map[string]func() error{
		"Eval":                    func() error { _, err := m.Eval(done, `ran++`, EvalGlobal); return err },
		"EvalValue":               func() error { _, err := m.EvalValue(done, `ran++`, EvalGlobal); return err },
		"EvalFile":                func() error { _, err := m.EvalFile(done, "a.js", `ran++`, EvalGlobal); return err },
		"EvalThis":                func() error { _, err := m.EvalThis(done, m.GlobalObject(), `ran++`, EvalGlobal); return err },
		"EvalThisValue":           func() error { _, err := m.EvalThisValue(done, m.GlobalObject(), `ran++`, EvalGlobal); return err },
		"EvalBytecode":            func() error { _, err := m.EvalBytecode(done, code); return err },
		"EvalBytecodeValue":       func() error { _, err := m.EvalBytecodeValue(done, code); return err },
		"EvalSharedBytecode":      func() error { _, err := m.EvalSharedBytecode(done, shared); return err },
		"EvalSharedBytecodeValue": func() error { _, err := m.EvalSharedBytecodeValue(done, shared); return err },
		"Compile":                 func() error { _, err := m.Compile(done, `ran++`, EvalGlobal); return err },
		"Call":                    func() error { _, err := m.Call(done, "f"); return err },
		"CallValue":               func() error { _, err := m.CallValue(done, "f"); return err },
		"Value.Call":              func() error { _, err := f.Call(done, UndefinedValue); return err },
		"Value.CallValue":         func() error { _, err := f.CallValue(done, UndefinedValue); return err },
		"ExecutePendingJobs":      func() error { _, err := m.ExecutePendingJobs(done); return err },
		"Await":                   func() error { _, err := m.Await(done, UndefinedValue); return err },
		"GC":                      func() error { return m.GC(done, FullGC) },
	} {
		if _, err := m.Eval(bg, `Promise.resolve().then(() => { jobs++ })`, EvalGlobal); err != nil {
			t.Fatal(err)
		}
		wantCause(t, name, call(), context.Canceled)
		if n, err := m.ExecutePendingJobs(bg); n != 0 || err != nil {
			t.Fatalf("after %s with a done context %d jobs ran, %v, want the job queued before it dropped", name, n, err)
		}
	}
	if got, err := m.Eval(bg, `[ran, jobs]`, EvalGlobal); err != nil || got.(*Object).String() != `[0,0]` {
		t.Fatalf("after the calls with a done context: %v, %v, want [0,0]", got, err)
	}
}

// A call with a context done already drops the calls of async Go functions
// in flight, as a stop does: the context of the call is canceled and an
// Await of its promise ends with ErrNeverSettles.
func TestCtxDoneBeforeCallDropsAsync(t *testing.T) {
	m := newTestVM(t)
	gate := make(chan struct{})
	defer close(gate)
	canceled := make(chan struct{})
	if err := m.RegisterAsyncFunc("wait", func(ctx context.Context) (string, error) {
		select {
		case <-gate:
			return "late", nil
		case <-ctx.Done():
			close(canceled)
			return "", ctx.Err()
		}
	}); err != nil {
		t.Fatal(err)
	}
	p, err := m.EvalValue(bg, `wait()`, EvalGlobal)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Free()
	_, err = m.Eval(canceledCtx(), `1`, EvalGlobal)
	wantCause(t, "Eval", err, context.Canceled)
	select {
	case <-canceled:
	case <-time.After(10 * time.Second):
		t.Fatal("the call with a done context did not cancel the async call in flight")
	}
	if _, err := m.Await(bg, p); !errors.Is(err, ErrNeverSettles) {
		t.Fatalf("Await of the dropped call: %v, want ErrNeverSettles", err)
	}
}

// A nil context is an error, and runs nothing.
func TestCtxNil(t *testing.T) {
	m := newTestVM(t)
	//lint:ignore SA1012 the nil context is what is tested
	if _, err := m.Eval(nil, `globalThis.ran = 1`, EvalGlobal); !errors.Is(err, errNilCtx) { //nolint:staticcheck
		t.Fatalf("Eval with a nil context: %v", err)
	}
	if got, _ := m.Eval(bg, `globalThis.ran`, EvalGlobal); got != (Undefined{}) {
		t.Fatalf("a call with a nil context ran: %v", got)
	}
}

// A context canceled during the call stops it at its next poll with
// context.Canceled, and its deadline with context.DeadlineExceeded, before
// the eval timeout. The eval timeout matches DeadlineExceeded too. The VM
// takes the next call.
func TestCtxStopsCall(t *testing.T) {
	m := newTestVM(t)
	if err := m.setEvalTimeout(time.Hour); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(20*time.Millisecond, cancel)
	start := time.Now()
	_, err := m.Eval(ctx, `for (;;) {}`, EvalGlobal)
	wantCause(t, "cancel", err, context.Canceled)
	if d := time.Since(start); d > time.Second {
		t.Fatalf("the cancel took %v to stop the call", d)
	}

	dl, cancelDL := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancelDL()
	_, err = m.Eval(dl, `for (;;) {}`, EvalGlobal)
	wantCause(t, "deadline", err, context.DeadlineExceeded)

	if err := m.setEvalTimeout(20 * time.Millisecond); err != nil {
		t.Fatal(err)
	}
	far, cancelFar := context.WithTimeout(context.Background(), time.Hour)
	defer cancelFar()
	_, err = m.Eval(far, `for (;;) {}`, EvalGlobal)
	wantCause(t, "eval timeout", err, context.DeadlineExceeded)

	if got, err := m.Eval(bg, `6 * 7`, EvalGlobal); err != nil || got != 42 {
		t.Fatalf("after the stops: %v, %v", got, err)
	}
}

// The context of a call that ends once the call has returned does not stop
// the next call, whatever the timing: the next call runs a fixed piece of
// work to its end. A pool of VMs cancels the context of each render as it
// gets the VM back, so a cancel races the next render on the VM all the
// time.
func TestCtxLateCancel(t *testing.T) {
	m := newTestVM(t)
	if _, err := m.Eval(bg, `function work() { let s = 0; for (let i = 0; i < 20000; i++) s += i; return s }`, EvalGlobal); err != nil {
		t.Fatal(err)
	}
	for i := range 300 {
		ctx, cancel := context.WithCancel(context.Background())
		if _, err := m.Call(ctx, "work"); err != nil {
			t.Fatalf("round %d: the first call: %v", i, err)
		}
		var wg sync.WaitGroup
		wg.Go(func() {
			if i%2 == 0 {
				time.Sleep(time.Duration(i%7) * 10 * time.Microsecond)
			}
			cancel()
		})
		if got, err := m.Call(bg, "work"); err != nil || got != 199990000 {
			t.Fatalf("round %d: a late cancel stopped the next call: %v, %v", i, got, err)
		}
		wg.Wait()
	}
}

// The same, with the cancel made just as the first call leaves, before it
// gives the VM back: the next call still runs to its end.
func TestCtxCancelAsCallLeaves(t *testing.T) {
	m := newTestVM(t)
	ctx, cancel := context.WithCancel(context.Background())
	leaveHook = func() {
		leaveHook = nil
		cancel()
		// Long enough for anything the cancel set off to land.
		time.Sleep(5 * time.Millisecond)
	}
	defer func() { leaveHook = nil }()
	if _, err := m.Eval(ctx, `1`, EvalGlobal); err != nil {
		t.Fatalf("the call that returned as its context was canceled: %v", err)
	}
	if leaveHook != nil {
		t.Fatal("the hook did not run")
	}
	got, err := m.Eval(bg, `let s = 0; for (let i = 0; i < 300000; i++) s += i; s`, EvalGlobal)
	if err != nil || got != 44999850000.0 {
		t.Fatalf("the next call: %v, %v", got, err)
	}
}

// In a Go function that javascript called, the context of an inner call
// stops the outermost call too, when it ends during the inner call and when
// it is done before the inner call starts. One that ends once the inner call
// returned changes nothing.
func TestCtxInnerCall(t *testing.T) {
	m := newTestVM(t)
	var inner context.Context
	var innerErr error
	if err := m.RegisterFunc("inner", func(src string) {
		_, innerErr = m.Eval(inner, src, EvalGlobal)
	}, false); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	inner = ctx
	time.AfterFunc(20*time.Millisecond, cancel)
	_, err := m.Eval(bg, `inner('for (;;) {}'); 'went on'`, EvalGlobal)
	wantCause(t, "the inner call", innerErr, context.Canceled)
	wantCause(t, "the outer call", err, context.Canceled)

	inner = canceledCtx()
	_, err = m.Eval(bg, `globalThis.after = 0; inner('globalThis.ran = 1'); for (;;) { after++ }`, EvalGlobal)
	wantCause(t, "the inner call with a done context", innerErr, context.Canceled)
	wantCause(t, "the outer call of an inner call with a done context", err, context.Canceled)
	if got, _ := m.Eval(bg, `globalThis.ran`, EvalGlobal); got != (Undefined{}) {
		t.Fatalf("the inner call with a done context ran: %v", got)
	}

	// The Go function ignores the error of the inner call and the script
	// ends right after it: the outer call stops all the same, and drops its
	// jobs, as when the context ends during the inner call. A catch of the
	// script does not see the stop.
	for _, src := range []string{
		`globalThis.j = 0; Promise.resolve().then(() => { j++ }); inner('1'); 'went on'`,
		`globalThis.j = 0; Promise.resolve().then(() => { j++ }); try { inner('1') } catch { } 'went on'`,
	} {
		got, err := m.Eval(bg, src, EvalGlobal)
		wantCause(t, "the inner call with a done context", innerErr, context.Canceled)
		if err == nil {
			t.Fatalf("%s: the outer call returned %v, want the stop of the inner context", src, got)
		}
		wantCause(t, "the outer call of an inner call with a done context that ends at once", err, context.Canceled)
		if n, err := m.ExecutePendingJobs(bg); n != 0 || err != nil {
			t.Fatalf("%s: %d jobs ran after the stop, %v, want them dropped", src, n, err)
		}
	}

	late, cancelLate := context.WithCancel(context.Background())
	inner = late
	if got, err := m.Eval(bg, `inner('1'); 'went on'`, EvalGlobal); err != nil || got != "went on" || innerErr != nil {
		t.Fatalf("an inner call: %v, %v, %v", got, err, innerErr)
	}
	cancelLate()
	if got, err := m.Eval(bg, `let s = 0; for (let i = 0; i < 300000; i++) s += i; s`, EvalGlobal); err != nil || got != 44999850000.0 {
		t.Fatalf("after a late cancel of an inner call: %v, %v", got, err)
	}
}

// The context of Await bounds the wait and the javascript Await runs: a
// cancel ends it at once with context.Canceled, as a stop, which drops the
// calls of async Go functions in flight and cancels their contexts.
func TestCtxAwait(t *testing.T) {
	m := newTestVM(t)
	stopped := make(chan struct{}, 1)
	if err := m.RegisterAsyncFunc("block", func(ctx context.Context) error {
		<-ctx.Done()
		stopped <- struct{}{}
		return ctx.Err()
	}); err != nil {
		t.Fatal(err)
	}
	p, err := m.EvalValue(bg, `block()`, EvalGlobal)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Free()
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(20*time.Millisecond, cancel)
	_, err = m.Await(ctx, p)
	wantCause(t, "Await of a call in flight", err, context.Canceled)
	select {
	case <-stopped:
	case <-time.After(10 * time.Second):
		t.Fatal("the context of the async call was not canceled")
	}
	if _, err := m.Await(bg, p); !errors.Is(err, ErrNeverSettles) {
		t.Fatalf("Await of the dropped call: %v, want ErrNeverSettles", err)
	}

	q, err := m.EvalValue(bg, `Promise.resolve().then(() => { for (;;) {} })`, EvalGlobal)
	if err != nil {
		t.Fatal(err)
	}
	defer q.Free()
	dl, cancelDL := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancelDL()
	_, err = m.Await(dl, q)
	wantCause(t, "Await of a job that runs for ever", err, context.DeadlineExceeded)
}

// The eval timeout is for each outermost call, and counts the time the call
// runs, not the time Await waits for an async Go function. The deadline of
// the context counts the wait too.
func TestEvalTimeoutPerCall(t *testing.T) {
	m := newTestVM(t)
	if err := m.setEvalTimeout(150 * time.Millisecond); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Eval(bg, `function busy(ms) { const t = Date.now(); while (Date.now() - t < ms) {} }`, EvalGlobal); err != nil {
		t.Fatal(err)
	}
	for i := range 3 {
		if _, err := m.Call(bg, "busy", 100); err != nil {
			t.Fatalf("call %d of 100 ms under a timeout of 150 ms: %v", i, err)
		}
	}
	if err := m.RegisterAsyncFunc("sleep", func(ctx context.Context, ms int) error {
		time.Sleep(time.Duration(ms) * time.Millisecond)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	p, err := m.EvalValue(bg, `(async () => { busy(50); await sleep(300); busy(50); return 'done' })()`, EvalGlobal)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Free()
	v, err := m.Await(bg, p)
	if err != nil {
		t.Fatalf("Await that waits 300 ms under a timeout of 150 ms: %v", err)
	}
	v.Free()

	q, err := m.EvalValue(bg, `sleep(300)`, EvalGlobal)
	if err != nil {
		t.Fatal(err)
	}
	defer q.Free()
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	_, err = m.Await(ctx, q)
	wantCause(t, "Await past the deadline of its context", err, context.DeadlineExceeded)
}
