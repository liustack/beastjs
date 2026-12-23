// Copyright (c) 2026 The liustack/beastjs Authors.
// SPDX-License-Identifier: MIT
// Use of this source code is governed by the MIT license in LICENSE at the
// root of this repository.

package beastjs

import (
	"runtime"
	"strconv"
	"testing"
	"time"

	"github.com/liustack/beastjs/internal/stopsweep"
)

// The work TextEncoder and TextDecoder do for a script stays inside the limits
// of its VM, with no limit on the length of the text: Go has a piece of
// textPiece bytes at a time, and the loops over the pieces are javascript.

// textLongN is the length of the text of textLong, in units.
const textLongN = 8 << 20

// textLong are single calls on a long text, after a setup that makes it of N
// units, textLongN. encode makes a Uint8Array of all its output, 24 MiB for
// the Chinese, which the engine clears a MiB at a time with a check before
// each.
var textLong = []struct {
	name, setup, call string
}{
	{"encode ASCII", `var s = 'abcdefgh'.repeat(N / 8)`, `new TextEncoder().encode(s)`},
	{"encode Latin-1", `var s = 'abcdéfgh'.repeat(N / 8)`, `new TextEncoder().encode(s)`},
	{"encode Chinese", `var s = '水火木金'.repeat(N / 4)`, `new TextEncoder().encode(s)`},
	{"encode ASCII in 16-bit units", `var s = '水' + 'abcdefgh'.repeat(N / 8)`, `new TextEncoder().encode(s)`},
	{"encode lone surrogates", `var s = '\ud800'.repeat(N)`, `new TextEncoder().encode(s)`},
	{"encodeInto", `var s = '水火木金'.repeat(N / 4), into = new Uint8Array(3 * N)`, `new TextEncoder().encodeInto(s, into)`},
	{"decode ASCII", `var b = new Uint8Array(N).fill(97)`, `new TextDecoder().decode(b)`},
	{"decode Chinese", `var b = new TextEncoder().encode('水火木金'.repeat(N / 4))`, `new TextDecoder().decode(b)`},
	{"decode invalid", `var b = new Uint8Array(N).fill(255)`, `new TextDecoder().decode(b)`},
	{"decode windows-1252", `var b = new Uint8Array(N).fill(0xE9)`, `new TextDecoder('latin1').decode(b)`},
	{"decode windows-1252 from 0x80", `var b = new Uint8Array(N).fill(0x80)`, `new TextDecoder('windows-1252', {fatal: true}).decode(b)`},
	{"decode a DataView with fatal", `var b = new DataView(new Uint8Array(N).fill(97).buffer, 1)`, `new TextDecoder('utf-8', {fatal: true}).decode(b)`},
}

// TestTextLongCallsStop stops each long call at many eval timeouts
// (stopsweep), so that a part of it with no check shows.
func TestTextLongCallsStop(t *testing.T) {
	for _, c := range textLong {
		t.Run(c.name, func(t *testing.T) {
			vm := newURLVM(t)
			if _, err := vm.Eval(bg, "var N = "+strconv.Itoa(textLongN)+"; "+c.setup+"; 1"); err != nil {
				t.Fatal(err)
			}
			stopsweep.Sweep(t, sweepVM{vm}, c.call+"; 1", textLongN, textPiece)
		})
	}
}

// textStuck are scripts that never end, each stuck in the work of the classes,
// and what each keeps, so that it needs more and more memory.
var textStuck = []struct{ name, js, hungry string }{
	{"encode short", `for (;;) e.encode('é水')`, `for (;;) keep.push(e.encode('é水'))`},
	{"encode a piece", `for (;;) e.encode(piece)`, `for (;;) keep.push(e.encode(piece))`},
	{"encode long", `for (;;) e.encode(text)`, `for (;;) keep.push(e.encode(text))`},
	{"encode a rope", `for (;;) e.encode(text + text)`, `for (;;) keep.push(e.encode(text + text))`},
	{"encodeInto", `for (;;) e.encodeInto(text, into)`, `for (;;) { var b = new Uint8Array(1 << 16); e.encodeInto(text, b); keep.push(b) }`},
	{"decode short", `for (;;) d.decode(short)`, `for (;;) keep.push(d.decode(short))`},
	{"decode long", `for (;;) d.decode(bytes)`, `for (;;) keep.push(d.decode(bytes))`},
	{"decode a stream", `for (;;) d.decode(short, {stream: true})`, `for (var s = '';;) s += d.decode(bytes, {stream: true})`},
	{"decode with fatal", `var f = new TextDecoder('utf-8', {fatal: true}); for (;;) try { f.decode(bad) } catch {}`, `for (;;) keep.push(new TextDecoder('utf-8', {fatal: true}).decode(bytes))`},
	{"labels", `for (;;) new TextDecoder(' '.repeat(100000) + 'utf-8')`, `for (;;) keep.push(new TextDecoder())`},
}

const textPrepare = `
	var e = new TextEncoder(), d = new TextDecoder();
	var text = 'aé水𝄞'.repeat(1 << 18), piece = 'é'.repeat(24 << 10), into = new Uint8Array(4 << 20);
	var bytes = e.encode(text), short = e.encode('é水'), bad = new Uint8Array(1 << 20).fill(97);
	bad[bad.length - 1] = 255;
	'ok'`

// TestTextStuckStops checks that each stuck script ends within the grace of its
// eval timeout, and that no call of Go starts after a stop asked inside the
// fifth one. The VM works after.
func TestTextStuckStops(t *testing.T) {
	slow := slowness(t)
	vm := newURLVM(t)
	urlEvalString(t, vm, textPrepare)
	for _, s := range textStuck {
		t.Run(s.name, func(t *testing.T) {
			const timeout = 20 * time.Millisecond
			late := time.Hour
			for try := 0; try < 3 && late > grace*slow; try++ {
				vm.setEvalTimeout(timeout)
				start := time.Now()
				_, err := vm.Eval(bg, quiet(s.js))
				late = min(late, time.Since(start)-timeout)
				vm.setEvalTimeout(0)
				urlWantUncatchable(t, err, true)
			}
			if late > grace*slow && !raceEnabled {
				t.Errorf("ended %v after its timeout of %v", late, timeout)
			}

			if s.name == "labels" {
				return // it calls no Go
			}
			calls, after := 0, -1
			callHook = func(enter bool) {
				if !enter {
					return
				}
				if calls++; calls == 5 {
					vm.interrupt()
					after = 0
				} else if after >= 0 {
					after++
				}
			}
			defer func() { callHook = nil }()
			_, err := vm.Eval(bg, quiet(s.js))
			callHook = nil
			urlWantUncatchable(t, err, true)
			if after != 0 {
				t.Errorf("%d calls started after the interrupt", after)
			}
			if got := urlEvalString(t, vm, textWorks); got != textWorksGave {
				t.Errorf("after the stops: %q", got)
			}
		})
	}
}

// TestTextOutOfMemory checks that each stuck script that keeps what it makes,
// and each long call with room for less than its result, ends with the out of
// memory error, and that the VM works after.
func TestTextOutOfMemory(t *testing.T) {
	run := func(t *testing.T, vm *VM, room int64, js string) {
		vm.GC(bg, FullGC)
		vm.setMemoryLimit(vm.MemorySize() + room)
		_, err := vm.Eval(bg, js)
		vm.setMemoryLimit(NoLimit)
		urlWantUncatchable(t, err, false)
		vm.GC(bg, FullGC)
		if got := urlEvalString(t, vm, textWorks); got != textWorksGave {
			t.Errorf("after running out of memory: %q", got)
		}
	}
	vm := newURLVM(t)
	urlEvalString(t, vm, textPrepare)
	for _, s := range textStuck {
		t.Run(s.name, func(t *testing.T) { run(t, vm, 8<<20, quiet("var keep = []; "+s.hungry)) })
	}
	for _, c := range textLong {
		if c.name == "encodeInto" {
			continue // it makes nothing that grows with the text
		}
		t.Run(c.name, func(t *testing.T) {
			vm := newURLVM(t)
			if _, err := vm.Eval(bg, "var N = 4 << 20; "+c.setup+"; 1"); err != nil {
				t.Fatal(err)
			}
			run(t, vm, 1<<20, c.call+"; 1")
		})
	}
}

// TestTextGoMemory checks that what Go allocates for a call does not grow with
// the text: at most a textScratch and a little a piece.
func TestTextGoMemory(t *testing.T) {
	if raceEnabled {
		t.Skip("the race detector makes sync.Pool drop some of what it is given")
	}
	const n = 8 << 20
	for _, c := range textLong {
		vm := newURLVM(t)
		if _, err := vm.Eval(bg, "var N = 8 << 20; "+c.setup+"; 1"); err != nil {
			t.Fatal(err)
		}
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		if _, err := vm.Eval(bg, c.call+"; 1"); err != nil {
			t.Fatal(err)
		}
		runtime.ReadMemStats(&after)
		if got := after.TotalAlloc - before.TotalAlloc; got > n/8 {
			t.Errorf("%s of %d units allocated %d bytes in Go", c.name, n, got)
		}
		vm.Close()
	}
}

// TestTextMemoryKept checks that a loop over the classes holds on to nothing in
// the VM.
func TestTextMemoryKept(t *testing.T) {
	vm := newURLVM(t)
	urlEvalString(t, vm, textPrepare)
	loop := `for (let i = 0; i < 50; i++) { d.decode(e.encode(text)); e.encodeInto(text, into); d.decode(short.subarray(0, 1), {stream: true}); try { new TextDecoder('x') } catch {} }`
	size := func() int64 {
		if _, err := vm.Eval(bg, quiet(loop)); err != nil {
			t.Fatal(err)
		}
		vm.GC(bg, FullGC)
		return vm.MemorySize()
	}
	size()
	first := size()
	if got := size(); got > first+4<<10 {
		t.Errorf("the memory of the VM went from %d to %d bytes", first, got)
	}
}
