// Copyright (c) 2026 The liustack/beastjs Authors.
// SPDX-License-Identifier: MIT
// Use of this source code is governed by the MIT license in LICENSE at the
// root of this repository.

package intl // import "github.com/liustack/beastjs/intl"

import (
	"errors"
	"runtime"
	"testing"
	"unsafe"

	"github.com/liustack/beastjs"
	"github.com/liustack/beastjs/internal/vmhook"
)

// caseCalls are long case mappings, with whether Go reads the text, which it
// does for the languages with rules of their own, and whether it changes it:
// where it does not, it writes no output.
var caseCalls = []struct {
	setup, call    string
	reads, changes bool
}{
	{`var s = 'istanbul '.repeat(N / 9)`, `s.toLocaleUpperCase('tr')`, true, true},
	{`var s = 'abcd '.repeat(N / 5)`, `s.toLocaleUpperCase('tr')`, true, false},
	{`var s = 'i\ud800'.repeat(N / 2)`, `s.toLocaleUpperCase('tr')`, true, true},
	{`var s = 'İIıi '.repeat(N / 5)`, `s.toLocaleLowerCase('tr')`, true, true},
	{`var s = 'İ\ud800I'.repeat(N / 3)`, `s.toLocaleLowerCase('tr')`, true, true},
	{`var s = 'i\u0307 '.repeat(N / 3)`, `s.toLocaleUpperCase('lt')`, true, true},
	{`var s = 'ÌÍĨ '.repeat(N / 4)`, `s.toLocaleLowerCase('lt')`, true, true},
	{`var s = 'άέή '.repeat(N / 4)`, `s.toLocaleUpperCase('el')`, true, true},
	{`var s = 'abc '.repeat(N / 4)`, `s.toLocaleUpperCase('el')`, true, false},
	{`var s = 'straße ŉ ά'.repeat(N / 10)`, `s.toLocaleUpperCase('en')`, false, false},
	{`var s = 'STRAẞE İ Σ'.repeat(N / 10)`, `s.toLocaleLowerCase('de')`, false, false},
	{`var s = 'straße ŉ ά'.repeat(N / 10)`, `s.toUpperCase()`, false, false},
	{`var s = 'STRAẞE İ Σ'.repeat(N / 10)`, `s.toLowerCase()`, false, false},
}

// caseSizes is the length of s as WTF-8, and of r as UTF-16 when it has a
// lone surrogate and as UTF-8 when not: what Go reads of the text, and what
// it writes of its output.
const caseSizes = `(function (s, r) {
	const wtf8 = (s) => {
		let n = 0;
		for (let i = 0; i < s.length; i++) {
			const c = s.charCodeAt(i);
			if (c < 0x80) n += 1;
			else if (c < 0x800) n += 2;
			else if (c >= 0xd800 && c < 0xdc00 && i + 1 < s.length && (s.charCodeAt(i + 1) & 0xfc00) === 0xdc00) { n += 4; i++; }
			else n += 3;
		}
		return n;
	};
	const lone = /[\ud800-\udbff](?![\udc00-\udfff])|(?<![\ud800-\udbff])[\udc00-\udfff]/.test(r);
	return [wtf8(s), lone ? 2 * r.length : wtf8(r)];
})`

// A long case mapping holds its text once and its output once, and nothing
// more that grows with them: the most Go holds during the call, the blocks of
// vmhook.Take and the text of vmhook.LongWTF8 with what it allocates in its
// heap, is at most twice the text and the output together. toUpperCase,
// toLowerCase and the languages with no rules of their own take nothing.
func TestCaseHoldsTextAndOutput(t *testing.T) {
	const n = 4 << 20
	var live, peak int64
	hold := func(size int64, give func()) func() {
		live += size
		peak = max(peak, live)
		given := false
		return func() {
			if !given {
				given = true
				live -= size
			}
			give()
		}
	}
	take, long := vmhook.Take, vmhook.LongWTF8
	vmhook.Take = func(vm any, size int) (unsafe.Pointer, func(), bool) {
		p, give, ok := take(vm, size)
		if ok {
			give = hold(int64(size), give)
		}
		return p, give, ok
	}
	vmhook.LongWTF8 = func(args any, i int) (string, func(), bool) {
		s, give, ok := long(args, i)
		if ok {
			give = hold(int64(len(s)), give)
		}
		return s, give, ok
	}
	defer func() { vmhook.Take, vmhook.LongWTF8 = take, long }()

	for _, c := range caseCalls {
		t.Run(c.call+" of "+c.setup, func(t *testing.T) {
			vm := newVM(t)
			setUp(t, vm, c.setup+`; var r = `+c.call, n)
			in := int64(eval(t, vm, caseSizes+`(s, r)[0]`).(int))
			out := int64(eval(t, vm, caseSizes+`(s, r)[1]`).(int))
			if !c.changes {
				out = 0
			}
			eval(t, vm, `r = undefined; 0`)
			runtime.GC()
			var before, after runtime.MemStats
			runtime.ReadMemStats(&before)
			live, peak = 0, 0
			eval(t, vm, `r = `+c.call+`; 0`)
			runtime.ReadMemStats(&after)
			held := peak + int64(after.TotalAlloc-before.TotalAlloc)
			if live != 0 {
				t.Errorf("%d bytes still held after the call", live)
			}
			// Room for the small allocations of an Eval, which do not grow
			// with the text.
			want := int64(64 << 10)
			if c.reads {
				want += 2 * (in + out)
			}
			t.Logf("Go held %.2f bytes a unit at most, the text %.2f and the output %.2f", float64(held)/n, float64(in)/n, float64(out)/n)
			if held > want {
				t.Errorf("Go held %d bytes at most for a text of %d bytes and an output of %d, want at most %d", held, in, out, want)
			}
		})
	}
}

// A case mapping with less room under the memory limit than its output ends
// with the out of memory error, and one with room gives what a VM with no
// limit gives.
func TestCaseWithinMemoryLimit(t *testing.T) {
	const n = 4 << 20
	for _, c := range caseCalls {
		if !c.changes {
			continue
		}
		t.Run(c.call+" of "+c.setup, func(t *testing.T) {
			vm := newVM(t)
			setUp(t, vm, c.setup+`; var want = `+c.call, n)
			vm.SetMemoryLimit(vm.MemorySize() + n/2)
			_, err := vm.Eval(`var got = `+c.call+`; 0`, beastjs.EvalGlobal)
			var e *beastjs.Error
			if !errors.As(err, &e) || !e.OutOfMemory {
				t.Errorf("with %d bytes of room for an output of %d units: %v, want the out of memory error", n/2, n, err)
			}
			vm.SetMemoryLimit(vm.MemorySize() + 64*n)
			if got := eval(t, vm, `var got = `+c.call+`; got === want`); got != true {
				t.Errorf("with room under the limit: not the output of a VM with no limit")
			}
		})
	}
}
