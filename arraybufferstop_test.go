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

// The eval timeout stops the making and the copy of a large buffer within a
// few polls: a new ArrayBuffer or typed array clears its bytes a MiB at a
// time with a read of the interrupt flag before each step, and slice, a typed
// array made from one of its type and set from one of its type copy theirs
// the same way. The copies that go element by element, a typed array made or
// set from one of another type and a slice whose species makes one of another
// type, read the flag every 1,024 elements, and a slice whose species makes
// an array over the same bytes every 65,536 bytes. A stop frees the buffer
// that was being made and ends the call with the interrupt, and the arrays
// the call read are as they were. Before, the clear and the copy of 128 MiB
// ran in one go, for hundreds of polls past the request, and the loops over
// 16 Mi elements to their end.
func TestArrayBufferNewStops(t *testing.T) {
	const setup = `var n = 1 << 27, u = new Uint8Array(n).fill(7), b = u.buffer, d = new Uint8Array(n).fill(5), i8 = new Int8Array(b, 0, n >> 3); ` +
		`class Other extends Uint8Array { static get [Symbol.species]() { return function (len) { return new Int8Array(len) } } }; ` +
		`class Same extends Uint8Array { static get [Symbol.species]() { return function (len) { return new Uint8Array(b, 1, len) } } }; ` +
		`var so = new Other(b, 0, n >> 3), ss = new Same(b, 0, n - 1); 0`
	// u is only read: every byte the checks look at is the 7 it was. d is
	// what set writes, a 7 or the 5 it was at each place
	const after = `[u.length === n, u[0], u[n - 1], b.byteLength === n, d.length === n, d[0] === 7 || d[0] === 5, d[n - 1] === 7 || d[n - 1] === 5].join()`
	const want = "true,7,7,true,true,true,true"
	for _, c := range []struct{ name, call, result string }{
		{"ArrayBuffer", `new ArrayBuffer(n)`, `r.byteLength === n && new Uint8Array(r)[n - 1] === 0`},
		{"Uint8Array", `new Uint8Array(n)`, `r.length === n && r[0] === 0 && r[n - 1] === 0`},
		{"Float64Array", `new Float64Array(n >> 3)`, `r.length === n >> 3 && r[(n >> 3) - 1] === 0`},
		{"buffer slice", `b.slice(1)`, `r.byteLength === n - 1 && new Uint8Array(r)[n - 2] === 7`},
		{"typed slice", `u.slice(1)`, `r.length === n - 1 && r[0] === 7 && r[n - 2] === 7`},
		{"from typed", `new Uint8Array(u)`, `r.length === n && r[0] === 7 && r[n - 1] === 7`},
		{"set", `d.set(u)`, `d[0] === 7 && d[n >> 1] === 7 && d[n - 1] === 7`},
		{"from another type", `new Int8Array(u.subarray(0, n >> 3))`, `r.length === n >> 3 && r[0] === 7 && r[(n >> 3) - 1] === 7`},
		{"set another type", `d.set(i8)`, `d[0] === 7 && d[(n >> 3) - 1] === 7 && d[n >> 3] === 5`},
		{"slice to another type", `so.slice(0)`, `r instanceof Int8Array && r.length === n >> 3 && r[0] === 7 && r[(n >> 3) - 1] === 7`},
		{"slice over its bytes", `ss.slice(0)`, `r.byteOffset === 1 && r.length === n - 1 && r[n - 2] === 7`},
	} {
		t.Run(c.name, func(t *testing.T) { bufferCallStops(t, setup, c.call, c.result, after, want) })
	}
}

// bufferCallStops times one call on a VM that ran setup, then stops a loop
// of the call at each sixth of that time. Each stop must be the uncatchable
// interrupt within copyStopPolls polls of the request, leave after equal to
// want and the memory of the VM as it was before the loop, and a call after
// it must give its result.
func bufferCallStops(t *testing.T, setup, call1, result, after, want string) {
	vm := func() *VM {
		m, err := NewVM(nil)
		if err != nil {
			t.Fatal(err)
		}
		m.setMemoryLimit(NoLimit)
		if _, err := m.Eval(bg, setup); err != nil {
			m.Close()
			t.Fatal(err)
		}
		return m
	}
	// one call, then a stop at each sixth of it
	m := vm()
	start := time.Now()
	_, err := m.Eval(bg, `var r = `+call1+`; 0`)
	call := time.Since(start)
	if err == nil {
		var v any
		if v, err = m.Eval(bg, result); err == nil && v != true {
			t.Fatalf("the result of one call: got %v, want true", v)
		}
	}
	if err == nil {
		var v any
		if v, err = m.Eval(bg, after); err == nil && v != want {
			t.Fatalf("after one call: got %v, want %s", v, want)
		}
	}
	m.Close()
	if err != nil {
		t.Fatal(err)
	}
	for k := 1; k <= 5; k++ {
		m := vm()
		if err := m.setEvalTimeout(max(call*time.Duration(k)/6, time.Millisecond)); err != nil {
			t.Fatal(err)
		}
		size := m.MemorySize()
		start := time.Now()
		_, err := m.Eval(bg, `for (;;) `+call1)
		took := time.Since(start)
		polls := m.h.StopPolls()
		if errors.Is(err, ErrBroken) {
			m.Close()
			t.Fatalf("killed after %v of a call of %v, want the interrupt", took, call)
		}
		var e *Error
		if !errors.As(err, &e) || !e.interrupted || !e.uncatchable {
			m.Close()
			t.Fatalf("got %v after %v, want interrupted", err, took)
		}
		if polls > copyStopPolls {
			t.Errorf("%d polls saw the request to stop, want at most %d (stopped %v after the start, in a call of %v)", polls, copyStopPolls, took, call)
		}
		t.Logf("stopped after %v of a call of %v, %d polls saw the request", took, call, polls)
		if err := m.setEvalTimeout(0); err != nil {
			t.Fatal(err)
		}
		if v, err := m.Eval(bg, after); err != nil || v != want {
			m.Close()
			t.Fatalf("the arrays after the stop: got %v, %v, want %s", v, err, want)
		}
		// the buffer the stop found half made is freed
		if err := m.GC(bg, FullGC); err != nil {
			t.Fatal(err)
		}
		if got := m.MemorySize(); got > size+(1<<20) {
			t.Errorf("MemorySize %d after the stop, %d before the call: the buffer being made was kept", got, size)
		}
		if v, err := m.Eval(bg, `var r = `+call1+`; `+result); err != nil || v != true {
			m.Close()
			t.Fatalf("a call after the stop: got %v, %v, want true", v, err)
		}
		m.Close()
	}
}
