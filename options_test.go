// Copyright (c) 2026 The liustack/beastjs Authors.
// SPDX-License-Identifier: MIT
// Use of this source code is governed by the MIT license in LICENSE at the
// root of this repository.

package beastjs // import "github.com/liustack/beastjs"

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func newOptionsVM(t *testing.T, o *Options) *VM {
	t.Helper()
	m, err := NewVM(o)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { m.Close() })
	return m
}

// A nil *Options and the zero Options are the defaults.
func TestOptionsDefaults(t *testing.T) {
	for name, o := range map[string]*Options{"nil": nil, "zero": {}} {
		t.Run(name, func(t *testing.T) {
			m := newOptionsVM(t, o)
			if got := m.MemoryUsage().MallocLimit; got != DefaultMemoryLimit {
				t.Errorf("memory limit %d, want %d", got, DefaultMemoryLimit)
			}
			if m.timeout != DefaultTimeout {
				t.Errorf("timeout %v, want %v", m.timeout, DefaultTimeout)
			}
		})
	}
}

// NoLimit takes the limit or the timeout off, a number sets it.
func TestOptionsLimits(t *testing.T) {
	m := newOptionsVM(t, &Options{MemoryLimit: NoLimit, Timeout: NoLimit})
	if got := m.MemoryUsage().MallocLimit; got != -1 {
		t.Errorf("memory limit %d, want none (-1)", got)
	}
	if m.timeout != 0 {
		t.Errorf("timeout %v, want none (0)", m.timeout)
	}
	m = newOptionsVM(t, &Options{Timeout: 30 * time.Millisecond})
	_, err := m.Eval(bg, `for (;;) {}`, EvalGlobal)
	if !errors.Is(err, ErrInterrupted) {
		t.Errorf("a loop with a timeout of 30 ms: %v", err)
	}
	// The limit has a VM of its own with the default timeout: on a slow
	// machine, filling 8 MiB can take longer than 30 ms.
	m = newOptionsVM(t, &Options{MemoryLimit: 8 << 20})
	if got := m.MemoryUsage().MallocLimit; got != 8<<20 {
		t.Errorf("memory limit %d, want %d", got, 8<<20)
	}
	_, err = m.Eval(bg, `const a = []; for (;;) a.push({x: a.length})`, EvalGlobal)
	if !errors.Is(err, ErrOutOfMemory) {
		t.Errorf("an allocation loop under 8 MiB: %v", err)
	}
}

func TestOptionsStackDepth(t *testing.T) {
	const src = `let d = 0; function f() { d++; f() } try { f() } catch (e) {} d`
	deep := func(o *Options) int {
		v, err := newOptionsVM(t, o).Eval(bg, src, EvalGlobal)
		if err != nil {
			t.Fatal(err)
		}
		return int(v.(float64))
	}
	if n := deep(nil); n < 4000 || n > 5001 {
		t.Errorf("default depth %d, want about 5000", n)
	}
	if n := deep(&Options{StackDepth: 100}); n < 50 || n > 101 {
		t.Errorf("depth %d, want about 100", n)
	}
	if n := deep(&Options{StackDepth: 10000}); n < 9000 {
		t.Errorf("depth %d, want about 10000", n)
	}
}

func TestOptionsClock(t *testing.T) {
	at := time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC)
	m := newOptionsVM(t, &Options{Clock: func() time.Time { return at }})
	if v, err := m.Eval(bg, `new Date().toISOString()`, EvalGlobal); err != nil || v != "2030-01-02T03:04:05.000Z" {
		t.Errorf("Date with Options.Clock: %v, %v", v, err)
	}
	// SetClock still changes it.
	m.SetClock(func() time.Time { return at.Add(time.Hour) })
	if v, err := m.Eval(bg, `new Date().toISOString()`, EvalGlobal); err != nil || v != "2030-01-02T04:04:05.000Z" {
		t.Errorf("Date after SetClock: %v, %v", v, err)
	}
}

func TestOptionsStrip(t *testing.T) {
	m := newOptionsVM(t, &Options{Strip: StripSource})
	if v, err := m.Eval(bg, `(function f() { return 1 }).toString()`, EvalGlobal); err != nil || v != "function f() {\n    [native code]\n}" {
		t.Errorf("toString with StripSource: %q, %v", v, err)
	}
	m = newOptionsVM(t, nil)
	if v, err := m.Eval(bg, `(function f() { return 1 }).toString()`, EvalGlobal); err != nil || !strings.Contains(v.(string), "return 1") {
		t.Errorf("toString by default: %q, %v", v, err)
	}
}

func TestOptionsTrackRejections(t *testing.T) {
	m := newOptionsVM(t, &Options{TrackRejections: 4})
	if _, err := m.Eval(bg, `Promise.reject(new Error('nobody'))`, EvalGlobal); err != nil {
		t.Fatal(err)
	}
	if _, err := m.ExecutePendingJobs(bg); err != nil {
		t.Fatal(err)
	}
	got, _, err := m.UnhandledRejections()
	if err != nil || len(got) != 1 || got[0].Message != "nobody" {
		t.Errorf("rejections %v, %v", got, err)
	}
}

// A setting that makes no sense is an error that says how to fix it, and
// no VM.
func TestOptionsInvalid(t *testing.T) {
	for _, c := range []struct {
		name string
		o    Options
		want string
	}{
		{"memory too small", Options{MemoryLimit: 1 << 10}, "MemoryLimit"},
		{"memory negative", Options{MemoryLimit: -5}, "NoLimit"},
		{"timeout negative", Options{Timeout: -time.Second}, "NoLimit"},
		{"stack negative", Options{StackDepth: -1}, "StackDepth"},
		{"stack too deep", Options{StackDepth: 10001}, "10000"},
		{"zone unknown", Options{TimeZone: "Mars/Olympus"}, "TimeZone"},
		{"strip unknown", Options{Strip: 4}, "Strip"},
		{"rejections negative", Options{TrackRejections: -1}, "TrackRejections"},
		{"rejections too many", Options{TrackRejections: MaxTrackedRejections + 1}, "TrackRejections"},
	} {
		t.Run(c.name, func(t *testing.T) {
			m, err := NewVM(&c.o)
			if err == nil {
				m.Close()
				t.Fatal("no error")
			}
			if m != nil {
				t.Errorf("a VM with the error %v", err)
			}
			if !strings.Contains(err.Error(), c.want) {
				t.Errorf("error %q does not name %q", err, c.want)
			}
		})
	}
}

// SetTimeout takes a duration above 0, or NoLimit for none. 0 and any other
// negative duration is an error that changes nothing: a program that sets what
// is left of a budget must not get the default or no limit when it is used up.
func TestSetTimeout(t *testing.T) {
	m := newOptionsVM(t, &Options{Timeout: time.Second})
	for _, c := range []struct {
		d    time.Duration
		want time.Duration
	}{{5 * time.Second, 5 * time.Second}, {NoLimit, 0}, {time.Minute, time.Minute}} {
		if err := m.SetTimeout(c.d); err != nil {
			t.Fatalf("SetTimeout(%v): %v", c.d, err)
		}
		if m.timeout != c.want {
			t.Errorf("timeout %v after SetTimeout(%v), want %v", m.timeout, c.d, c.want)
		}
	}
	for _, d := range []time.Duration{0, -time.Second, -2} {
		err := m.SetTimeout(d)
		if err == nil || !strings.Contains(err.Error(), "NoLimit") {
			t.Errorf("SetTimeout(%v): %v", d, err)
		}
	}
	if m.timeout != time.Minute {
		t.Errorf("timeout %v after a refused SetTimeout, want 1m", m.timeout)
	}
	m.Close()
	if err := m.SetTimeout(time.Second); !errors.Is(err, ErrClosed) {
		t.Errorf("SetTimeout of a closed VM: %v", err)
	}
}
