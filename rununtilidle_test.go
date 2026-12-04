// Copyright (c) 2026 The liustack/beastjs Authors.
// SPDX-License-Identifier: MIT
// Use of this source code is governed by the MIT license in LICENSE at the
// root of this repository.

package beastjs // import "github.com/liustack/beastjs"

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

// RunUntilIdle runs the jobs and applies the results of async Go functions,
// waiting for those in flight, until nothing is left: a call that a result
// starts is waited for too.
func TestRunUntilIdle(t *testing.T) {
	m := newTestVM(t)
	mustAsync(t, m, "load", func(ctx context.Context, name string) (string, error) {
		time.Sleep(5 * time.Millisecond)
		return "source of " + name, nil
	})
	if _, err := m.Eval(bg, `globalThis.got = [];
		load('a').then(v => { got.push(v); return load('b') }).then(v => got.push(v));
		Promise.resolve().then(() => got.push('job'))`, EvalGlobal); err != nil {
		t.Fatal(err)
	}
	if err := m.RunUntilIdle(bg); err != nil {
		t.Fatal(err)
	}
	if got, err := m.Eval(bg, `got.join()`, EvalGlobal); err != nil || got != "job,source of a,source of b" {
		t.Fatalf("got %v, %v", got, err)
	}
	wantNoAsync(t, m)
	// Nothing to do is no error.
	if err := m.RunUntilIdle(bg); err != nil {
		t.Fatal(err)
	}
}

// A job that throws, as a callback of a FinalizationRegistry can, does not
// stop the others: the first exception is the error, and the VM is good
// after it.
func TestRunUntilIdleJobThrows(t *testing.T) {
	m := finalizerVM(t, `done.push(held); throw new Error('callback ' + held)`)
	if err := m.SetGlobal("gc", func() error { return m.GC(bg, FullGC) }); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Eval(bg, `gc(); Promise.resolve().then(() => done.push('job'))`, EvalGlobal); err != nil {
		t.Fatal(err)
	}
	err := m.RunUntilIdle(bg)
	if err == nil || !strings.Contains(err.Error(), "callback ") {
		t.Fatalf("got %v, want the error of a callback", err)
	}
	if got, err := m.Eval(bg, `done.map(String).sort().join()`, EvalGlobal); err != nil || got != "0,1,2,job" {
		t.Fatalf("got %v, %v, want every job run", got, err)
	}
}

// A ctx that ends while RunUntilIdle waits is a stop: the calls in flight and
// the jobs queued are dropped, so a later RunUntilIdle has nothing to do, even
// once the Go function returns.
func TestRunUntilIdleCancelWhileWaiting(t *testing.T) {
	m := newTestVM(t)
	release := make(chan struct{})
	mustAsync(t, m, "slow", func(ctx context.Context) (string, error) {
		<-release
		return "late", nil
	})
	if _, err := m.Eval(bg, `globalThis.got = 'none'; slow().then(v => got = v)`, EvalGlobal); err != nil {
		t.Fatal(err)
	}
	waiting := awaitWaits(t)
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		<-waiting
		cancel()
	}()
	err := m.RunUntilIdle(ctx)
	wantCause(t, "RunUntilIdle canceled while it waits", err, context.Canceled)
	close(release)
	waitDropped(t, m)
	if err := m.RunUntilIdle(bg); err != nil {
		t.Fatal(err)
	}
	if got, err := m.Eval(bg, `got`, EvalGlobal); err != nil || got != "none" {
		t.Fatalf("got %v, %v, want none", got, err)
	}
}

// A ctx that is done before RunUntilIdle starts drops the same: whenever ctx
// ends, the stop leaves nothing of the queued work to the next call.
func TestRunUntilIdleCanceledBefore(t *testing.T) {
	m := newTestVM(t)
	release := make(chan struct{})
	mustAsync(t, m, "slow", func(ctx context.Context) (string, error) {
		<-release
		return "late", nil
	})
	if _, err := m.Eval(bg, `globalThis.got = [];
		slow().then(v => got.push(v));
		Promise.resolve().then(() => got.push('job'))`, EvalGlobal); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err := m.RunUntilIdle(ctx)
	wantCause(t, "RunUntilIdle of a canceled ctx", err, context.Canceled)
	close(release)
	waitDropped(t, m)
	if err := m.RunUntilIdle(bg); err != nil {
		t.Fatal(err)
	}
	if got, err := m.Eval(bg, `got.join()`, EvalGlobal); err != nil || got != "" {
		t.Fatalf("got %q, %v, want nothing run", got, err)
	}
}

// The deadline of ctx counts the wait, and the eval timeout counts only the
// javascript: a job that loops is stopped by the timeout, and the jobs after
// it are dropped.
func TestRunUntilIdleTimeout(t *testing.T) {
	m := newTestVM(t)
	mustAsync(t, m, "sleep", func(ctx context.Context, ms int) (int, error) {
		time.Sleep(time.Duration(ms) * time.Millisecond)
		return ms, nil
	})
	m.setEvalTimeout(100 * time.Millisecond)
	if _, err := m.Eval(bg, `globalThis.got = [];
		sleep(150).then(() => got.push('slept')).then(() => sleep(150)).then(() => got.push('again'))`, EvalGlobal); err != nil {
		t.Fatal(err)
	}
	if err := m.RunUntilIdle(bg); err != nil {
		t.Fatalf("the wait counted toward the timeout: %v", err)
	}
	if _, err := m.Eval(bg, `globalThis.got = [];
		Promise.resolve().then(() => { for (;;); });
		Promise.resolve().then(() => got.push('after'))`, EvalGlobal); err != nil {
		t.Fatal(err)
	}
	err := m.RunUntilIdle(bg)
	wantCause(t, "RunUntilIdle of a job that loops", err, context.DeadlineExceeded)
	if err := m.RunUntilIdle(bg); err != nil {
		t.Fatal(err)
	}
	if got, err := m.Eval(bg, `got.join()`, EvalGlobal); err != nil || got != "" {
		t.Fatalf("got %q, %v, want the job after the stop dropped", got, err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if _, err := m.Eval(bg, `sleep(5000)`, EvalGlobal); err != nil {
		t.Fatal(err)
	}
	err = m.RunUntilIdle(ctx)
	wantCause(t, "RunUntilIdle past the deadline of its ctx", err, context.DeadlineExceeded)
	waitDropped(t, m)
}

// RunUntilIdle is for the Go code that uses the VM: from a Go function that
// javascript called it is an error, and runs nothing.
func TestRunUntilIdleInsideCall(t *testing.T) {
	m := newTestVM(t)
	var inner error
	if err := m.SetGlobal("run", func() { inner = m.RunUntilIdle(bg) }); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Eval(bg, `globalThis.ran = false; Promise.resolve().then(() => ran = true); run(); ran`, EvalGlobal); err != nil {
		t.Fatal(err)
	}
	if inner == nil || !strings.Contains(inner.Error(), "inside a call") {
		t.Fatalf("got %v, want the error of a call inside a call", inner)
	}
	if got, err := m.Eval(bg, `ran`, EvalGlobal); err != nil || got != false {
		t.Fatalf("got %v, %v, want the job not run", got, err)
	}
}

// A closed VM returns ErrClosed.
func TestRunUntilIdleClosed(t *testing.T) {
	m, err := NewVM(nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := m.Close(); err != nil {
		t.Fatal(err)
	}
	if err := m.RunUntilIdle(bg); !errors.Is(err, ErrClosed) {
		t.Fatalf("got %v, want ErrClosed", err)
	}
}
