// Copyright (c) 2026 The liustack/beastjs Authors.
// SPDX-License-Identifier: MIT
// Use of this source code is governed by the MIT license in LICENSE at the
// root of this repository.

package beastjs // import "github.com/liustack/beastjs"

// GC collects and then runs the jobs the collection queued, the callbacks of
// a FinalizationRegistry, under the context of the call, and returns an
// error where a closed or broken VM would have panicked.

import (
	"context"
	"errors"
	"testing"
	"time"
)

// finalizerVM is a VM whose FinalizationRegistry calls fin(held) for each
// object it registered and the collection freed.
func finalizerVM(t *testing.T, fin string) *VM {
	t.Helper()
	m := newTestVM(t)
	if _, err := m.Eval(bg, `globalThis.done = []
		globalThis.reg = new FinalizationRegistry(held => { `+fin+` })
		;(() => { for (let i = 0; i < 3; i++) reg.register({}, i) })()`, EvalGlobal); err != nil {
		t.Fatal(err)
	}
	return m
}

// The callbacks run inside GC, of both kinds, and none is left queued.
func TestGCRunsFinalizers(t *testing.T) {
	for _, kind := range []GCKind{FullGC, YoungGC} {
		m := finalizerVM(t, `done.push(held)`)
		if err := m.GC(bg, kind); err != nil {
			t.Fatalf("GC %d: %v", kind, err)
		}
		if got, err := m.Eval(bg, `done.sort().join()`, EvalGlobal); err != nil || got != "0,1,2" {
			t.Fatalf("GC %d: the callbacks ran for %v, %v, want 0,1,2", kind, got, err)
		}
		if n, err := m.ExecutePendingJobs(bg); n != 0 || err != nil {
			t.Fatalf("GC %d left %d jobs, %v", kind, n, err)
		}
	}
}

// A callback that throws is the error of GC, and the others run. The VM is
// good after it.
func TestGCFinalizerThrows(t *testing.T) {
	m := finalizerVM(t, `done.push(held); if (held === 1) throw new TypeError('fin ' + held)`)
	err := m.GC(bg, FullGC)
	var e *Error
	if !errors.As(err, &e) || e.Error() != "TypeError: fin 1" || errors.Is(err, ErrInterrupted) || errors.Is(err, ErrBroken) {
		t.Fatalf("GC: %v, want the TypeError of the callback", err)
	}
	if got, err := m.Eval(bg, `done.length`, EvalGlobal); err != nil || got != 3 {
		t.Fatalf("after GC: %v callbacks ran, %v, want 3", got, err)
	}
}

// A callback that runs for ever stops at the deadline of ctx, as a stop:
// the VM takes more calls.
func TestGCFinalizerStops(t *testing.T) {
	m := finalizerVM(t, `for (;;) {}`)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	err := m.GC(ctx, FullGC)
	if !errors.Is(err, ErrInterrupted) || !errors.Is(err, context.DeadlineExceeded) || errors.Is(err, ErrBroken) {
		t.Fatalf("GC: %v, want the stop of the deadline", err)
	}
	if got, err := m.Eval(bg, `1 + 1`, EvalGlobal); err != nil || got != 2 {
		t.Fatalf("after the stop: %v, %v", got, err)
	}
	if n, err := m.ExecutePendingJobs(bg); n != 0 || err != nil {
		t.Fatalf("the stop left %d jobs, %v", n, err)
	}
	if err := m.GC(canceledCtx(), FullGC); !errors.Is(err, context.Canceled) {
		t.Fatalf("GC with a done context: %v", err)
	}
	if err := m.GC(bg, GCKind(7)); err == nil {
		t.Fatal("GC of an unknown kind")
	}
}

// GC of a closed VM returns ErrClosed, and of a killed one ErrBroken, with
// no panic.
func TestGCClosedOrBroken(t *testing.T) {
	m, err := NewVM(nil)
	if err != nil {
		t.Fatal(err)
	}
	m.Close()
	if err := m.GC(bg, FullGC); !errors.Is(err, ErrClosed) {
		t.Fatalf("GC of a closed VM: %v", err)
	}
	if _, err := m.ReleaseMemory(); !errors.Is(err, ErrClosed) {
		t.Fatalf("ReleaseMemory of a closed VM: %v", err)
	}
	killed, err := killedVMWith(t, newTestVM(t), nestedEntries["Eval"])
	if !errors.Is(err, ErrBroken) {
		t.Fatalf("the kill: %v", err)
	}
	for _, kind := range []GCKind{FullGC, YoungGC} {
		if err := killed.GC(bg, kind); !errors.Is(err, ErrBroken) {
			t.Fatalf("GC %d of a killed VM: %v", kind, err)
		}
	}
	if _, err := killed.ReleaseMemory(); !errors.Is(err, ErrBroken) {
		t.Fatalf("ReleaseMemory of a killed VM: %v", err)
	}
}

// A fault of the engine in the collection is an error that matches
// ErrBroken, and Close frees the VM after it.
func TestGCFault(t *testing.T) {
	m, err := NewVM(nil)
	if err != nil {
		t.Fatal(err)
	}
	rt := m.rt
	m.rt = 0
	var gcErr error
	p := panicked(func() { gcErr = m.GC(bg, FullGC) })
	m.rt = rt
	if p != nil {
		t.Fatalf("GC panicked: %v", p)
	}
	if !errors.Is(gcErr, ErrBroken) {
		t.Fatalf("GC that faulted: %v, want ErrBroken", gcErr)
	}
	if err := m.GC(bg, FullGC); !errors.Is(err, ErrBroken) {
		t.Fatalf("GC after the fault: %v", err)
	}
	if err := m.Close(); err != nil {
		t.Fatal(err)
	}
}

// flipCtx is a context that is not done when GC checks it before the
// collection and is done when the jobs after it start: one that ends during
// the collection.
type flipCtx struct {
	context.Context
	n            int
	open, closed chan struct{}
}

func newFlipCtx() *flipCtx {
	c := &flipCtx{Context: context.Background(), open: make(chan struct{}), closed: make(chan struct{})}
	close(c.closed)
	return c
}

func (c *flipCtx) Done() <-chan struct{} {
	c.n++
	if c.n == 1 {
		return c.open
	}
	return c.closed
}

func (c *flipCtx) Err() error {
	if c.n > 1 {
		return context.Canceled
	}
	return nil
}

// A ctx that ends during the collection is the error of GC, a stop: the
// callbacks the collection queued are dropped, as after any stop.
func TestGCCtxEndsInTheCollection(t *testing.T) {
	m := finalizerVM(t, `done.push(held)`)
	if err := m.GC(newFlipCtx(), FullGC); !errors.Is(err, context.Canceled) || !errors.Is(err, ErrInterrupted) {
		t.Fatalf("GC: %v, want the stop of the canceled context", err)
	}
	if n, err := m.ExecutePendingJobs(bg); n != 0 || err != nil {
		t.Fatalf("after GC %d jobs ran, %v, want the callbacks dropped", n, err)
	}
	if got, err := m.Eval(bg, `done.join()`, EvalGlobal); err != nil || got != "" {
		t.Fatalf("the callbacks ran for %v, %v", got, err)
	}
}

// The eval timeout counts the callbacks and not the collection before them:
// a collection longer than the timeout leaves the callbacks all of it.
func TestGCTimeoutCountsTheCallbacks(t *testing.T) {
	m := newTestVM(t)
	m.setMemoryLimit(1 << 30)
	if _, err := m.Eval(bg, `globalThis.keep = Array.from({length: 1e6}, (_, i) => ({i, next: {i}}))`, EvalGlobal); err != nil {
		t.Fatal(err)
	}
	took := time.Duration(1<<63 - 1)
	for range 3 {
		start := time.Now()
		if err := m.GC(bg, FullGC); err != nil {
			t.Fatal(err)
		}
		took = min(took, time.Since(start))
	}
	if took < 4*time.Millisecond {
		t.Skipf("a collection took %v, too short to time against", took)
	}
	if _, err := m.Eval(bg, `globalThis.done = []
		globalThis.reg = new FinalizationRegistry(held => { for (let i = 0; i < 1e4; i++) {} done.push(held) })
		;(() => { for (let i = 0; i < 3; i++) reg.register({}, i) })()`, EvalGlobal); err != nil {
		t.Fatal(err)
	}
	m.setEvalTimeout(took / 2)
	if err := m.GC(bg, FullGC); err != nil {
		t.Fatalf("GC with an eval timeout of %v, half a collection: %v", took/2, err)
	}
	m.setEvalTimeout(time.Second)
	if got, err := m.Eval(bg, `done.length`, EvalGlobal); err != nil || got != 3 {
		t.Fatalf("%v callbacks ran, %v, want 3", got, err)
	}
}

// GC from a Go function that javascript called only collects: the jobs
// queued, the callbacks the collection queued among them, run after the
// script, as promise jobs do, and not in the middle of it.
func TestGCNested(t *testing.T) {
	for _, kind := range []GCKind{FullGC, YoungGC} {
		m := finalizerVM(t, `done.push(held)`)
		if err := m.RegisterFunc("gc", func() error { return m.GC(bg, kind) }, false); err != nil {
			t.Fatal(err)
		}
		got, err := m.Eval(bg, `globalThis.log = []; Promise.resolve().then(() => log.push('job'))
			gc(); log.push('after gc'); [log.join(), done.length].join()`, EvalGlobal)
		if err != nil || got != "after gc,0" {
			t.Fatalf("GC %d inside a call: %v, %v, want after gc,0: no job and no callback in the script", kind, got, err)
		}
		if n, err := m.ExecutePendingJobs(bg); n != 4 || err != nil {
			t.Fatalf("GC %d inside a call: %d jobs ran after the script, %v, want the job and the 3 callbacks", kind, n, err)
		}
		if got, err := m.Eval(bg, `[log.join(), done.sort().join()].join()`, EvalGlobal); err != nil || got != "after gc,job,0,1,2" {
			t.Fatalf("GC %d inside a call: after the jobs %v, %v", kind, got, err)
		}
	}
}
