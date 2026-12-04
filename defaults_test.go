// Copyright (c) 2026 The liustack/beastjs Authors.
// SPDX-License-Identifier: MIT
// Use of this source code is governed by the MIT license in LICENSE at the
// root of this repository.

package beastjs // import "github.com/liustack/beastjs"

import (
	"errors"
	"testing"
	"time"
)

// A new VM has the default memory limit and eval timeout.
func TestNewVMDefaults(t *testing.T) {
	m := newTestVM(t)
	if got := m.MemoryUsage().MallocLimit; got != DefaultMemoryLimit {
		t.Errorf("memory limit %d, want %d", got, DefaultMemoryLimit)
	}
	if m.timeout != DefaultEvalTimeout {
		t.Errorf("eval timeout %v, want %v", m.timeout, DefaultEvalTimeout)
	}
}

// SetMemoryLimit(^uintptr(0)) and SetEvalTimeout(0) take the defaults off.
func TestNewVMDefaultsOff(t *testing.T) {
	m := newTestVM(t)
	m.setMemoryLimit(^uintptr(0))
	if got := m.MemoryUsage().MallocLimit; got != -1 {
		t.Errorf("memory limit %d after SetMemoryLimit(^uintptr(0)), want none (-1)", got)
	}
	// More than the default limit.
	if v, err := m.Eval(bg, `'x'.repeat(160 << 20).length`, EvalGlobal); err != nil || v != 160<<20 {
		t.Errorf("a string of 160 MiB with no limit: %v, %v", v, err)
	}
	for _, d := range []time.Duration{0, -time.Second} {
		if err := m.setEvalTimeout(d); err != nil {
			t.Fatal(err)
		}
		if m.timeout != d {
			t.Errorf("eval timeout %v after SetEvalTimeout(%v)", m.timeout, d)
		}
	}
}

// A VM nobody set up stops a script that allocates without end at the
// default limit, whatever the script catches, and stays good for more calls.
func TestDefaultMemoryLimitStops(t *testing.T) {
	m := newTestVM(t)
	_, err := m.Eval(bg, `try { const a = []; for (;;) a.push('x'.repeat(1 << 20) + a.length) } catch (e) { 'caught' }`, EvalGlobal)
	var e *Error
	if !errors.As(err, &e) || !e.oom || !e.uncatchable {
		t.Fatalf("got %v, want an uncatchable out of memory error", err)
	}
	if v, err := m.Eval(bg, `6 * 7`, EvalGlobal); err != nil || v != 42 {
		t.Fatalf("Eval after: %v, %v", v, err)
	}
}

// A VM nobody set up stops a script that runs without end at the default
// timeout, whatever the script catches.
func TestDefaultEvalTimeoutStops(t *testing.T) {
	if testing.Short() {
		t.Skip("waits for the default timeout")
	}
	t.Parallel()
	m := newTestVM(t)
	start := time.Now()
	_, err := m.Eval(bg, `try { for (;;) {} } catch (e) { 'caught' }`, EvalGlobal)
	took := time.Since(start)
	var e *Error
	if !errors.As(err, &e) || !e.interrupted || !e.uncatchable {
		t.Fatalf("got %v, want an uncatchable interrupted error", err)
	}
	if took < DefaultEvalTimeout || took > 3*DefaultEvalTimeout {
		t.Errorf("stopped after %v, want about %v", took, DefaultEvalTimeout)
	}
}
