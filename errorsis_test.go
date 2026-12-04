// Copyright (c) 2026 The liustack/beastjs Authors.
// SPDX-License-Identifier: MIT
// Use of this source code is governed by the MIT license in LICENSE at the
// root of this repository.

package beastjs // import "github.com/liustack/beastjs"

// Why a call ended, told with errors.Is: ErrOutOfMemory, ErrInterrupted
// with what stopped it, ErrBroken and ErrClosed. Nothing a script throws
// matches any of them, and a closed or broken VM returns an error where a
// method returns one, and does not panic.

import (
	"context"
	"errors"
	"testing"
	"time"
)

// isWhat lists the sentinels err matches.
func isWhat(err error) (got [6]bool) {
	for i, target := range []error{ErrOutOfMemory, ErrInterrupted, ErrBroken, ErrClosed, context.DeadlineExceeded, context.Canceled} {
		got[i] = errors.Is(err, target)
	}
	return got
}

func TestErrorsIs(t *testing.T) {
	type want = [6]bool // oom, interrupted, broken, closed, deadline, canceled
	m := newTestVM(t)

	_, err := m.Eval(bg, `throw new InternalError('interrupted')`, EvalGlobal)
	if err == nil {
		// No InternalError in the global object: throw one made as the
		// engine names its own.
		_, err = m.Eval(bg, `const e = new Error('interrupted'); e.name = 'InternalError'; throw e`, EvalGlobal)
	}
	if got := isWhat(err); got != (want{}) {
		t.Errorf("a thrown error named as a stop matches %v", got)
	}

	m.setEvalTimeout(10 * time.Millisecond)
	_, err = m.Eval(bg, `for (;;) {}`, EvalGlobal)
	if got := isWhat(err); got != (want{false, true, false, false, true, false}) {
		t.Errorf("the eval timeout: %v matches %v", err, got)
	}
	m.setEvalTimeout(time.Hour)

	limited := newTestVM(t)
	limited.setMemoryLimit(4 << 20)
	_, err = limited.Eval(bg, `(() => { const a = []; for (;;) a.push({}) })()`, EvalGlobal)
	if got := isWhat(err); got != (want{true, false, false, false, false, false}) {
		t.Errorf("out of memory: %v matches %v", err, got)
	}
	if got, err := limited.Eval(bg, `1 + 1`, EvalGlobal); err != nil || got != 2 {
		t.Errorf("after out of memory: %v, %v", got, err)
	}

	killed, err := killedVMWith(t, newTestVM(t), nestedEntries["Eval"])
	if got := isWhat(err); !got[1] || !got[2] || got[0] || got[3] {
		t.Errorf("a kill: %v matches %v, want ErrInterrupted and ErrBroken", err, got)
	}
	if _, err := killed.Eval(bg, `1`, EvalGlobal); isWhat(err) != (want{false, false, true, false, false, false}) {
		t.Errorf("a call after a kill: %v matches %v, want only ErrBroken", err, isWhat(err))
	}
}

// A closed VM returns ErrClosed from each method that returns an error, and
// its memory reads are 0.
func TestClosedVM(t *testing.T) {
	m, err := NewVM(nil)
	if err != nil {
		t.Fatal(err)
	}
	f, err := m.EvalValue(bg, `(function () {})`, EvalGlobal)
	if err != nil {
		t.Fatal(err)
	}
	if err := m.Close(); err != nil {
		t.Fatal(err)
	}
	for name, call := range map[string]func() error{
		"Eval":               func() error { _, err := m.Eval(bg, `1`, EvalGlobal); return err },
		"EvalValue":          func() error { _, err := m.EvalValue(bg, `1`, EvalGlobal); return err },
		"EvalFile":           func() error { _, err := m.EvalFile(bg, "a.js", `1`, EvalGlobal); return err },
		"EvalBytecode":       func() error { _, err := m.EvalBytecode(bg, []byte{1}); return err },
		"Compile":            func() error { _, err := m.Compile(bg, `1`, EvalGlobal); return err },
		"Call":               func() error { _, err := m.Call(bg, "f"); return err },
		"CallValue":          func() error { _, err := m.CallValue(bg, "f"); return err },
		"Value.Call":         func() error { _, err := f.Call(bg, UndefinedValue); return err },
		"ExecutePendingJobs": func() error { _, err := m.ExecutePendingJobs(bg); return err },
		"Await":              func() error { _, err := m.Await(bg, UndefinedValue); return err },
		"NewString":          func() error { _, err := m.NewString("s"); return err },
		"NewObjectValue":     func() error { _, err := m.NewObjectValue(); return err },
		"NewArray":           func() error { _, err := m.NewArray(); return err },
		"NewAtom":            func() error { _, err := m.NewAtom("a"); return err },
		"RegisterFunc":       func() error { return m.RegisterFunc("f", func() {}, false) },
		"RegisterAsyncFunc":  func() error { return m.RegisterAsyncFunc("g", func(context.Context) error { return nil }) },
		"ReleaseMemory":      func() error { _, err := m.ReleaseMemory(); return err },
		"SetEvalTimeout":     func() error { return m.setEvalTimeout(time.Second) },
		"Value.Any":          func() error { _, err := f.Any(); return err },
	} {
		var err error
		if p := panicked(func() { err = call() }); p != nil {
			t.Errorf("%s of a closed VM panicked: %v", name, p)
			continue
		}
		if !errors.Is(err, ErrClosed) {
			t.Errorf("%s of a closed VM: %v, want ErrClosed", name, err)
		}
	}
	if m.MemorySize() != 0 || m.MemoryFree() != 0 || m.GCThreshold() != 0 || m.MemoryUsage() != (MemoryUsage{}) {
		t.Error("a closed VM reports memory")
	}
	m.SetGCThreshold(1 << 20)
}

// A fault of the engine ends the call with an error that matches ErrBroken
// and unwraps to the fault, and every call after returns ErrBroken. Close
// frees the VM.
func TestFaultIsAnError(t *testing.T) {
	m, err := NewVM(nil)
	if err != nil {
		t.Fatal(err)
	}
	var callErr error
	withoutContext(m, func() {
		if p := panicked(func() { _, callErr = m.Eval(bg, `1`, EvalGlobal) }); p != nil {
			t.Fatalf("the fault panicked: %v", p)
		}
	})
	if !errors.Is(callErr, ErrBroken) || errors.Is(callErr, ErrInterrupted) {
		t.Fatalf("the call that faulted: %v, want an error that matches ErrBroken only", callErr)
	}
	var re interface{ RuntimeError() }
	if !errors.As(callErr, &re) {
		t.Fatalf("the error %v does not unwrap to the runtime error of the fault", callErr)
	}
	if _, err := m.Eval(bg, `1`, EvalGlobal); !errors.Is(err, ErrBroken) {
		t.Fatalf("the call after the fault: %v, want ErrBroken", err)
	}
	if err := m.Close(); err != nil {
		t.Fatal(err)
	}
}

// A fault of the engine as Close frees the VM is the error of Close, not a
// panic, and the next Close frees what is left.
func TestCloseFaultIsAnError(t *testing.T) {
	m, err := NewVM(nil)
	if err != nil {
		t.Fatal(err)
	}
	m.ctx = 0
	var closeErr error
	if p := panicked(func() { closeErr = m.Close() }); p != nil {
		t.Fatalf("Close panicked: %v", p)
	}
	if !errors.Is(closeErr, ErrBroken) {
		t.Fatalf("Close that faulted: %v, want an error that matches ErrBroken", closeErr)
	}
	if err := m.Close(); err != nil {
		t.Fatalf("the Close after: %v", err)
	}
}
