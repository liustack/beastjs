// Copyright (c) 2026 The liustack/beastjs Authors.
// SPDX-License-Identifier: MIT
// Use of this source code is governed by the MIT license in LICENSE at the
// root of this repository.

package beastjs

import (
	"fmt"
	"strings"
	"testing"
)

// countLoads sets loadHook for the test and returns the count of the loads
// of url.js it sees.
func countLoads(t *testing.T) *int {
	t.Helper()
	n := new(int)
	urlLoadHook = func() { *n++ }
	t.Cleanup(func() { urlLoadHook = nil })
	return n
}

// registered is a fresh VM with no limits.
func registered(t *testing.T) *VM {
	t.Helper()
	vm, err := NewVM(nil)
	if err != nil {
		t.Fatal(err)
	}
	vm.setMemoryLimit(^uintptr(0))
	vm.setEvalTimeout(0)
	t.Cleanup(func() { vm.Close() })
	return vm
}

// works is what a script that uses both classes answers once they are made.
const (
	works     = `new URL('?a=1', 'http://h/p').searchParams.get('a') + ' ' + new URLSearchParams('b=2').get('b')`
	worksGave = "1 2"
)

// TestURLRegisterIsLazy checks that NewVM does not load url.js: a page that
// never touches URL or URLSearchParams never pays for them, and looking at
// the global object as a whole does not make them either. The first touch
// of one makes both, once.
func TestURLRegisterIsLazy(t *testing.T) {
	loads := countLoads(t)
	vm := registered(t)
	for _, js := range []string{
		`'ok'`,
		`String(Object.keys(globalThis).length)`,
		`String('URL' in globalThis) + Object.prototype.hasOwnProperty.call(globalThis, 'URLSearchParams')`,
		`for (const k in globalThis) {} 'ok'`,
		`JSON.stringify(Object.getOwnPropertyNames(globalThis).filter(k => k.startsWith('URL')))`,
		`function f() { return typeof globalThis.URL; } 'ok'`,
	} {
		urlEvalString(t, vm, js)
		if *loads != 0 {
			t.Fatalf("%s loaded url.js", js)
		}
	}
	if got := urlEvalString(t, vm, `f()`); got != "function" {
		t.Fatalf("typeof URL: %s", got)
	}
	if got := urlEvalString(t, vm, works); got != worksGave || *loads != 1 {
		t.Fatalf("got %q after %d loads, want %q after 1", got, *loads, worksGave)
	}

	// A script that names either in a function it does not call, or
	// declares it with var, does not make them: the first call does.
	vm = registered(t)
	urlEvalString(t, vm, `function g() { return URLSearchParams; } var URL; 'ok'`)
	if *loads != 1 {
		t.Fatalf("a script naming URLSearchParams in a function it does not call loaded url.js %d times", *loads-1)
	}
	if got := urlEvalString(t, vm, `g().name + ' ' + URL.name`); got != "URLSearchParams URL" || *loads != 2 {
		t.Fatalf("got %q after %d loads, want %q after 1", got, *loads-1, "URLSearchParams URL")
	}
}

// TestURLPageBindings: a let that took the name of a built-in does not change
// what url.js uses.
func TestURLPageBindings(t *testing.T) {
	vm := registered(t)
	urlEvalString(t, vm, `let String = null, Object = null, Reflect = null, Array = null, Symbol = null, TypeError = null, RangeError = null; 'ok'`)
	if got := urlEvalString(t, vm, works); got != worksGave {
		t.Errorf("got %q, want %q", got, worksGave)
	}
}

// TestURLEachFirstTouch makes each of the ways a script reaches a global its
// first touch of URL or URLSearchParams, a fresh VM for each. Each loads
// url.js once and gives what it gave when the classes were made at once.
func TestURLEachFirstTouch(t *testing.T) {
	for _, c := range [][2]string{
		{`typeof URL`, "function"},
		{`typeof URLSearchParams`, "function"},
		{`URL.name`, "URL"},
		{`globalThis.URLSearchParams.name`, "URLSearchParams"},
		{`Reflect.get(globalThis, 'URL').name`, "URL"},
		{`JSON.stringify(Object.getOwnPropertyDescriptor(globalThis, 'URL'))`, `{"writable":true,"enumerable":false,"configurable":true}`},
		{`typeof Object.getOwnPropertyDescriptors(globalThis).URLSearchParams.value`, "function"},
		{`new URL('http://h/a').pathname`, "/a"},
		{`String(new URLSearchParams('a=1'))`, "a=1"},
		{`URL.canParse('x:') + ''`, "true"},
		{`const {URL: U} = globalThis; U.name`, "URL"},
		{`with (globalThis) { URL.name }`, "URL"},
		{`(0, eval)('URL').name`, "URL"},
		{`Object.assign({}, Object.getOwnPropertyDescriptors(globalThis)).URL.value.name`, "URL"},
		{`URL = 1; typeof URL`, "number"},
		{`globalThis.URL = 2; String(URL)`, "2"},
		{`delete globalThis.URL; typeof URL + ' ' + typeof URLSearchParams`, "undefined function"},
		{`Object.defineProperty(globalThis, 'URL', {value: 3}); String(URL)`, "3"},
		{`Object.freeze(globalThis); String(Object.isFrozen(globalThis)) + typeof URL`, "truefunction"},
		{`var URL; typeof URL`, "function"},
		{`function URL() {} URL.name + (URL.prototype.href === undefined)`, "URLtrue"},
	} {
		t.Run(c[0], func(t *testing.T) {
			loads := countLoads(t)
			vm := registered(t)
			if got := urlEvalString(t, vm, c[0]); got != c[1] {
				t.Errorf("got %q, want %q", got, c[1])
			}
			if *loads > 1 {
				t.Errorf("url.js loaded %d times", *loads)
			}
			if got := urlEvalString(t, vm, `typeof URLSearchParams === 'function' ? new URLSearchParams('z=9').get('z') : 'none'`); got != "9" {
				t.Errorf("URLSearchParams after it: %s", got)
			}
		})
	}
}

// TestURLFunctionThenConst declares a function URL over the unmade property,
// then a const URL in a later script. The const keeps its value and stays
// read-only whatever happens to the property of the global object after.
func TestURLFunctionThenConst(t *testing.T) {
	vm := registered(t)
	for _, c := range [][2]string{
		{`(0, eval)('function URL() { return "decl"; }'); typeof URL`, "function"},
		{`const URL = {lex: 1}; typeof URL`, "object"},
		{`delete globalThis.URL; globalThis.URL = 5; JSON.stringify(URL) + ' ' + globalThis.URL`, `{"lex":1} 5`},
		{`try { URL = 6; 'assigned' } catch (e) { e.name }`, "TypeError"},
	} {
		if got := urlEvalString(t, vm, c[0]); got != c[1] {
			t.Errorf("%s: got %q, want %q", c[0], got, c[1])
		}
	}
}

// TestURLPageFirst: a page that gives URL or URLSearchParams a value of its own,
// or closes the global object to new properties, before it touches either,
// sees what it would see in a browser: its own value, and the classes where
// it left them. A page that only named them, in a function that reads them
// later, leaves them to be made then.
func TestURLPageFirst(t *testing.T) {
	for _, c := range []struct {
		before, check, want string
	}{
		{`globalThis.URL = 1; ''`, `typeof URL + ' ' + typeof URLSearchParams`, "number function"},
		{`globalThis.URLSearchParams = 1; ''`, `typeof URL + ' ' + typeof URLSearchParams`, "function number"},
		{`Object.preventExtensions(globalThis); ''`, `typeof URL + ' ' + typeof URLSearchParams`, "function function"},
		{`Object.defineProperty(globalThis, 'URLSearchParams', {value: 0}); ''`, `typeof URL + ' ' + URLSearchParams`, "function 0"},
		{`var early = () => typeof URL + ' ' + typeof URLSearchParams; ''`, `early()`, "function function"},
	} {
		t.Run(c.before, func(t *testing.T) {
			vm := registered(t)
			urlEvalString(t, vm, c.before)
			if got := urlEvalString(t, vm, c.check); got != c.want {
				t.Errorf("got %q, want %q", got, c.want)
			}
		})
	}
}

// TestURLFirstUseOnLowMemory runs out of memory in the first use of URL, at
// limits below the smallest it works with. The use fails, and once memory is
// back the next one makes the classes and works.
func TestURLFirstUseOnLowMemory(t *testing.T) {
	firstUseWith := func(limit uintptr) (*VM, string, int) {
		loads := countLoads(t)
		vm := registered(t)
		// What the engine makes on first touch, as JSON, the page has
		// touched already, as in intl's test of the same.
		urlEvalString(t, vm, `JSON; ''`)
		vm.GC(bg, FullGC)
		vm.setMemoryLimit(vm.MemorySize() + limit)
		v, err := vm.Eval(bg, works, EvalGlobal)
		got := fmt.Sprint(v)
		if err != nil {
			got = "error: " + err.Error()
		}
		return vm, got, *loads
	}
	lo, hi := uintptr(0), uintptr(4<<20)
	if _, got, _ := firstUseWith(hi); got != worksGave {
		t.Fatalf("first use with %d bytes more: %s", hi, got)
	}
	for hi-lo > 256 {
		mid := (lo + hi) / 2
		if _, got, _ := firstUseWith(mid); got == worksGave {
			hi = mid
		} else {
			lo = mid
		}
	}
	failedLoads := 0
	for limit := hi - 256; limit > 0 && limit > hi-32<<10; limit -= 512 {
		vm, got, loads := firstUseWith(limit)
		if got == worksGave {
			continue
		}
		if !strings.HasPrefix(got, "error: ") {
			t.Fatalf("first use with %d bytes more: %q", limit, got)
		}
		if loads != 0 {
			failedLoads++
		}
		vm.setMemoryLimit(^uintptr(0))
		if got := urlEvalString(t, vm, works); got != worksGave {
			t.Fatalf("after a first use with %d bytes more failed: %q", limit, got)
		}
	}
	if failedLoads == 0 {
		t.Fatal("no first use failed inside the load")
	}
}

// TestURLFirstUseOnDeepStack makes the first use of URL at every depth below the
// stack limit, deepest first. The deep ones fail with a javascript
// exception, the first one with room to spare makes the classes.
func TestURLFirstUseOnDeepStack(t *testing.T) {
	loads := countLoads(t)
	vm := registered(t)
	vm.setMaxStackSize(400)
	got := urlEvalString(t, vm, `
		const failures = [];
		let result;
		const down = function () {
			try {
				down();
			} catch (e) {
			}
			if (result === undefined) {
				try {
					result = new globalThis.URL('http://h/a').pathname;
				} catch (e) {
					failures.push(e.name);
				}
			}
		};
		down();
		result + ' ' + (failures.length > 0)`)
	if got != "/a true" {
		t.Fatalf("got %q", got)
	}
	if *loads < 2 {
		t.Fatalf("url.js loaded %d times, want a failed load before the one that worked", *loads)
	}
	if got := urlEvalString(t, vm, works); got != worksGave {
		t.Fatalf("then: %s", got)
	}
}

// TestURLFirstUseInterrupted interrupts the first use of URL at every point of
// a whole period of the engine's interrupt checks, a fresh VM for each. The
// use ends with the interrupt, or works when the interrupt lands after it,
// and the next use works.
func TestURLFirstUseInterrupted(t *testing.T) {
	const period = 10100 // a little over the engine's 10000 between checks
	step := 7
	if raceEnabled {
		step = 101
	}
	cut := 0
	for k := 0; k <= period; k += step {
		loads := countLoads(t)
		vm, err := NewVM(nil)
		if err != nil {
			t.Fatal(err)
		}
		if err := vm.SetGlobal("interrupt", hostFunc(func([]any) (any, error) {
			vm.interrupt()
			return nil, nil
		})); err != nil {
			t.Fatal(err)
		}
		if _, err := vm.Eval(bg, fmt.Sprintf(`for (let i = 0; i < %d; i++) {}`, k), EvalGlobal); err != nil {
			t.Fatal(err)
		}
		_, err = vm.Eval(bg, `interrupt(); new globalThis.URL('http://h/a').pathname; for (;;) {}`, EvalGlobal)
		urlWantUncatchable(t, err, true)
		first := *loads
		if got := urlEvalString(t, vm, works); got != worksGave {
			t.Fatalf("interrupted %d instructions later, then: %q", k, got)
		}
		if first > 0 && *loads > first {
			cut++
		}
		vm.Close()
	}
	t.Logf("%d interrupts landed in a load of url.js", cut)
	if cut == 0 {
		t.Fatal("no interrupt landed in a load of url.js")
	}
}
