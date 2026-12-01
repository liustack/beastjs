// Copyright (c) 2026 The liustack/beastjs Authors.
// SPDX-License-Identifier: MIT
// Use of this source code is governed by the MIT license in LICENSE at the
// root of this repository.

package url

import (
	"fmt"
	"strings"
	"testing"

	"github.com/liustack/beastjs"
)

// countLoads sets loadHook for the test and returns the count of the loads
// of url.js it sees.
func countLoads(t *testing.T) *int {
	t.Helper()
	n := new(int)
	loadHook = func() { *n++ }
	t.Cleanup(func() { loadHook = nil })
	return n
}

// registered is a fresh VM with no limits, on which Register ran.
func registered(t *testing.T) *beastjs.VM {
	t.Helper()
	vm, err := beastjs.NewVM()
	if err != nil {
		t.Fatal(err)
	}
	vm.SetMemoryLimit(^uintptr(0))
	vm.SetEvalTimeout(0)
	t.Cleanup(func() { vm.Close() })
	if err := Register(vm); err != nil {
		t.Fatal(err)
	}
	return vm
}

// works is what a script that uses both classes answers once they are made.
const (
	works     = `new URL('?a=1', 'http://h/p').searchParams.get('a') + ' ' + new URLSearchParams('b=2').get('b')`
	worksGave = "1 2"
)

// TestRegisterIsLazy checks that Register does not load url.js: a page that
// never touches URL or URLSearchParams never pays for them, and looking at
// the global object as a whole does not make them either. The first touch
// of one makes both, once.
func TestRegisterIsLazy(t *testing.T) {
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
		evalString(t, vm, js)
		if *loads != 0 {
			t.Fatalf("%s loaded url.js", js)
		}
	}
	if got := evalString(t, vm, `f()`); got != "function" {
		t.Fatalf("typeof URL: %s", got)
	}
	if got := evalString(t, vm, works); got != worksGave || *loads != 1 {
		t.Fatalf("got %q after %d loads, want %q after 1", got, *loads, worksGave)
	}

	// A script that names either in a function it does not call, or
	// declares it with var, does not make them: the first call does.
	vm = registered(t)
	evalString(t, vm, `function g() { return URLSearchParams; } var URL; 'ok'`)
	if *loads != 1 {
		t.Fatalf("a script naming URLSearchParams in a function it does not call loaded url.js %d times", *loads-1)
	}
	if got := evalString(t, vm, `g().name + ' ' + URL.name`); got != "URLSearchParams URL" || *loads != 2 {
		t.Fatalf("got %q after %d loads, want %q after 1", got, *loads-1, "URLSearchParams URL")
	}
}

// TestRegisterAfterPageBindings checks Register after code of the page ran.
// A let that took the name of a built-in does not change what url.js uses.
// A page that replaced globalThis gets URL and URLSearchParams on that
// object, as before they were made on first touch, both when the engine
// can wait to make them and when it cannot (a proxy).
func TestRegisterAfterPageBindings(t *testing.T) {
	const onGlobalThis = `Object.hasOwn(globalThis, 'URL') + ' ' + Object.hasOwn(this, 'URL') + ' ' + Object.hasOwn(globalThis, 'URLSearchParams') + ' ' + new globalThis.URL('http://h/a').pathname`
	for _, c := range [][3]string{
		{`let String = null, Object = null, Reflect = null, Array = null, Symbol = null, TypeError = null, RangeError = null; 'ok'`, works, worksGave},
		{`globalThis.globalThis = Object.create(this); 'ok'`, onGlobalThis, "true false true /a"},
		{`globalThis.globalThis = new Proxy(Object.create(this), {}); 'ok'`, onGlobalThis, "true false true /a"},
		{`globalThis.globalThis = new Proxy({}, {}); 'ok'`, onGlobalThis, "true false true /a"},
	} {
		t.Run(c[0], func(t *testing.T) {
			vm, err := beastjs.NewVM()
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { vm.Close() })
			evalString(t, vm, c[0])
			if err := Register(vm); err != nil {
				t.Fatal(err)
			}
			if got := evalString(t, vm, c[1]); got != c[2] {
				t.Errorf("got %q, want %q", got, c[2])
			}
		})
	}
}

// TestEachFirstTouch makes each of the ways a script reaches a global its
// first touch of URL or URLSearchParams, a fresh VM for each. Each loads
// url.js once and gives what it gave when Register made the classes.
func TestEachFirstTouch(t *testing.T) {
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
			if got := evalString(t, vm, c[0]); got != c[1] {
				t.Errorf("got %q, want %q", got, c[1])
			}
			if *loads > 1 {
				t.Errorf("url.js loaded %d times", *loads)
			}
			if got := evalString(t, vm, `typeof URLSearchParams === 'function' ? new URLSearchParams('z=9').get('z') : 'none'`); got != "9" {
				t.Errorf("URLSearchParams after it: %s", got)
			}
		})
	}
}

// TestFunctionThenConst declares a function URL over the unmade property,
// then a const URL in a later script. The const keeps its value and stays
// read-only whatever happens to the property of the global object after.
func TestFunctionThenConst(t *testing.T) {
	vm := registered(t)
	for _, c := range [][2]string{
		{`(0, eval)('function URL() { return "decl"; }'); typeof URL`, "function"},
		{`const URL = {lex: 1}; typeof URL`, "object"},
		{`delete globalThis.URL; globalThis.URL = 5; JSON.stringify(URL) + ' ' + globalThis.URL`, `{"lex":1} 5`},
		{`try { URL = 6; 'assigned' } catch (e) { e.name }`, "TypeError"},
	} {
		if got := evalString(t, vm, c[0]); got != c[1] {
			t.Errorf("%s: got %q, want %q", c[0], got, c[1])
		}
	}
}

// TestRegisterAfterPage runs Register on a VM where the page has given URL or
// URLSearchParams a value of its own, or made the global object closed to new
// properties. Register then makes the classes at once, as it always did, and
// puts them in place or fails as it did. A page that only named them, in a
// function that reads them later, leaves them to be made then.
func TestRegisterAfterPage(t *testing.T) {
	for _, c := range []struct {
		before, check, want string
		loads               int
	}{
		{`globalThis.URL = 1; ''`, `typeof URL + ' ' + typeof URLSearchParams`, "function function", 1},
		{`globalThis.URLSearchParams = 1; ''`, `typeof URL + ' ' + typeof URLSearchParams`, "function function", 1},
		{`Object.preventExtensions(globalThis); ''`, ``, "fails", 0},
		{`Object.defineProperty(globalThis, 'URLSearchParams', {value: 0}); ''`, `typeof URL + ' ' + URLSearchParams`, "fails", 0},
		{`var early = () => typeof URL + ' ' + typeof URLSearchParams; early()`, `early()`, "function function", 0},
	} {
		t.Run(c.before, func(t *testing.T) {
			loads := countLoads(t)
			vm, err := beastjs.NewVM()
			if err != nil {
				t.Fatal(err)
			}
			defer vm.Close()
			evalString(t, vm, c.before)
			err = Register(vm)
			if c.want == "fails" {
				if err == nil {
					t.Fatal("Register took the VM")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if *loads != c.loads {
				t.Errorf("Register loaded url.js %d times, want %d", *loads, c.loads)
			}
			if got := evalString(t, vm, c.check); got != c.want {
				t.Errorf("got %q, want %q", got, c.want)
			}
		})
	}
}

// TestFirstUseOnLowMemory runs out of memory in the first use of URL, at
// limits below the smallest it works with. The use fails, and once memory is
// back the next one makes the classes and works.
func TestFirstUseOnLowMemory(t *testing.T) {
	firstUseWith := func(limit uintptr) (*beastjs.VM, string, int) {
		loads := countLoads(t)
		vm := registered(t)
		// What the engine makes on first touch, as JSON, the page has
		// touched already, as in intl's test of the same.
		evalString(t, vm, `JSON; ''`)
		vm.RunGC()
		vm.SetMemoryLimit(vm.MemorySize() + limit)
		v, err := vm.Eval(works, beastjs.EvalGlobal)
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
		vm.SetMemoryLimit(^uintptr(0))
		if got := evalString(t, vm, works); got != worksGave {
			t.Fatalf("after a first use with %d bytes more failed: %q", limit, got)
		}
	}
	if failedLoads == 0 {
		t.Fatal("no first use failed inside the load")
	}
}

// TestFirstUseOnDeepStack makes the first use of URL at every depth below the
// stack limit, deepest first. The deep ones fail with a javascript
// exception, the first one with room to spare makes the classes.
func TestFirstUseOnDeepStack(t *testing.T) {
	loads := countLoads(t)
	vm := registered(t)
	vm.SetMaxStackSize(400)
	got := evalString(t, vm, `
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
	if got := evalString(t, vm, works); got != worksGave {
		t.Fatalf("then: %s", got)
	}
}

// TestFirstUseInterrupted interrupts the first use of URL at every point of
// a whole period of the engine's interrupt checks, a fresh VM for each. The
// use ends with the interrupt, or works when the interrupt lands after it,
// and the next use works.
func TestFirstUseInterrupted(t *testing.T) {
	const period = 10100 // a little over the engine's 10000 between checks
	step := 7
	if raceEnabled {
		step = 101
	}
	cut := 0
	for k := 0; k <= period; k += step {
		loads := countLoads(t)
		vm, err := beastjs.NewVM()
		if err != nil {
			t.Fatal(err)
		}
		if err := Register(vm); err != nil {
			t.Fatal(err)
		}
		if err := vm.RegisterHostFunc("interrupt", func([]any) (any, error) {
			vm.Interrupt()
			return nil, nil
		}); err != nil {
			t.Fatal(err)
		}
		if _, err := vm.Eval(fmt.Sprintf(`for (let i = 0; i < %d; i++) {}`, k), beastjs.EvalGlobal); err != nil {
			t.Fatal(err)
		}
		_, err = vm.Eval(`interrupt(); new globalThis.URL('http://h/a').pathname; for (;;) {}`, beastjs.EvalGlobal)
		wantUncatchable(t, err, true)
		first := *loads
		if got := evalString(t, vm, works); got != worksGave {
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
