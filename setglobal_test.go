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
)

// evalTrue evaluates js, which is to give true.
func evalTrue(t *testing.T, m *VM, js string) {
	t.Helper()
	r, err := m.Eval(context.Background(), js, EvalGlobal)
	if err != nil {
		t.Fatalf("%s: %v", js, err)
	}
	if r != true {
		t.Fatalf("%s: %v, want true", js, r)
	}
}

func mustSetGlobal(t *testing.T, m *VM, name string, v any) {
	t.Helper()
	if err := m.SetGlobal(name, v); err != nil {
		t.Fatalf("SetGlobal(%q): %v", name, err)
	}
}

// A Go function converts its arguments to the types of its parameters, and
// its results back.
func TestSetGlobalFunc(t *testing.T) {
	m := newTestVM(t)
	mustSetGlobal(t, m, "add", func(a, b int) int { return a + b })
	mustSetGlobal(t, m, "join", func(sep string, parts ...string) string { return strings.Join(parts, sep) })
	mustSetGlobal(t, m, "none", func() {})
	mustSetGlobal(t, m, "two", func() (int, string) { return 1, "a" })
	evalTrue(t, m, `add(2, 3) === 5`)
	evalTrue(t, m, `join("-", "a", "b", "c") === "a-b-c"`)
	evalTrue(t, m, `none() === undefined`)
	evalTrue(t, m, `JSON.stringify(two()) === '[1,"a"]'`)
	evalTrue(t, m, `add.name === "add" && add.length === 2 && join.length === 1`)
	evalTrue(t, m, `try { add(1); false } catch (e) { e instanceof TypeError }`)
	evalTrue(t, m, `try { add("1", 2); false } catch (e) { e instanceof TypeError }`)
}

// A non-nil error as the last result is thrown, as a Builtin throws it, and
// the other results are left out.
func TestSetGlobalFuncError(t *testing.T) {
	m := newTestVM(t)
	fail := false
	mustSetGlobal(t, m, "check", func(s string) (string, error) {
		if fail {
			return "", errors.New("bad " + s)
		}
		return "ok " + s, nil
	})
	mustSetGlobal(t, m, "rangeErr", func() error { return &Error{Name: "RangeError", Message: "out"} })
	mustSetGlobal(t, m, "fine", func() error { return nil })
	mustSetGlobal(t, m, "pair", func(ok bool) (int, string, error) {
		if !ok {
			return 0, "", errors.New("no pair")
		}
		return 7, "x", nil
	})
	evalTrue(t, m, `check("a") === "ok a"`)
	fail = true
	evalTrue(t, m, `try { check("a"); false } catch (e) { e instanceof TypeError && e.message === "bad a" }`)
	evalTrue(t, m, `try { rangeErr(); false } catch (e) { e instanceof RangeError && e.message === "out" }`)
	evalTrue(t, m, `fine() === undefined`)
	evalTrue(t, m, `JSON.stringify(pair(true)) === '[7,"x"]'`)
	evalTrue(t, m, `try { pair(false); false } catch (e) { e.message === "no pair" }`)
}

// A Value returned with a non-nil error is freed: the call hands back the
// references of the results it does not convert.
func TestSetGlobalFuncErrorFreesValues(t *testing.T) {
	m := newTestVM(t)
	mustSetGlobal(t, m, "f", func(v Value) (Value, error) { return v.Dup(), errors.New("no") })
	evalTrue(t, m, `try { f({}); false } catch (e) { e.message === "no" }`)
	objects := func() int64 {
		if err := m.GC(context.Background(), FullGC); err != nil {
			t.Fatal(err)
		}
		return m.MemoryUsage().ObjCount
	}
	before := objects()
	evalTrue(t, m, `for (let i = 0; i < 1000; i++) try { f({}) } catch {}; true`)
	if after := objects(); after > before+100 {
		t.Errorf("%d objects after 1000 calls, %d before", after, before)
	}
}

// func(Args) (Value, error) converts nothing, as a Builtin, and belongs to
// the VM: it takes no place among the Builtins of the process, and goes with
// its function.
func TestSetGlobalArgsFunc(t *testing.T) {
	m := newTestVM(t)
	before := len(*builtins.list.Load())
	handles := m.h.Handles()
	for i := range 1000 {
		mustSetGlobal(t, m, "twice", func(a Args) (Value, error) {
			n, ok := a.Number(0)
			if !ok {
				return Value{}, &Error{Name: "TypeError", Message: "not a number"}
			}
			return m.NewFloat64(n*2 + float64(i-i)), nil
		})
	}
	if after := len(*builtins.list.Load()); after != before {
		t.Errorf("the process has %d Builtins after SetGlobal, %d before", after, before)
	}
	evalTrue(t, m, `twice(21) === 42 && twice.name === "twice"`)
	evalTrue(t, m, `try { twice("a"); false } catch (e) { e instanceof TypeError && e.message === "not a number" }`)
	if err := m.GC(context.Background(), FullGC); err != nil {
		t.Fatal(err)
	}
	if h := m.h.Handles(); h > handles+1 {
		t.Errorf("%d handles after the functions replaced were collected, %d before", h, handles)
	}
}

var setGlobalBuiltin = NewBuiltin("triple", 1, func(a Args) (Value, error) {
	n, _ := a.Number(0)
	return a.VM().NewFloat64(n * 3), nil
})

// A *Builtin becomes its function object, named as the Builtin is.
func TestSetGlobalBuiltin(t *testing.T) {
	m := newTestVM(t)
	mustSetGlobal(t, m, "t3", setGlobalBuiltin)
	evalTrue(t, m, `t3(5) === 15 && t3.name === "triple" && t3.length === 1`)
	if err := m.SetGlobal("nilBuiltin", (*Builtin)(nil)); err == nil {
		t.Error("SetGlobal of a nil *Builtin returned no error")
	}
}

// Async(f) runs f on a goroutine of its own and gives javascript a promise.
func TestSetGlobalAsync(t *testing.T) {
	m := newTestVM(t)
	mustSetGlobal(t, m, "later", Async(func(ctx context.Context, n int) (int, error) { return n + 1, nil }))
	mustSetGlobal(t, m, "fails", Async(func(ctx context.Context) error { return errors.New("async no") }))
	ctx := context.Background()
	p, err := m.EvalValue(ctx, `later(41).then((n) => n === 42)`, EvalGlobal)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Free()
	r, err := m.Await(ctx, p)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Free()
	if g, _ := r.Any(); g != true {
		t.Errorf("later(41) gave %v", g)
	}
	q, err := m.EvalValue(ctx, `fails().catch((e) => e.message)`, EvalGlobal)
	if err != nil {
		t.Fatal(err)
	}
	defer q.Free()
	s, err := m.Await(ctx, q)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Free()
	if g, _ := s.Any(); g != "async no" {
		t.Errorf("fails() rejected with %v", g)
	}
	for _, f := range []any{nil, 1, func() {}, func(int) error { return nil }, func(context.Context) int { return 0 }} {
		if err := m.SetGlobal("bad", Async(f)); err == nil {
			t.Errorf("SetGlobal of Async(%T) returned no error", f)
		}
	}
}

// A Value is borrowed: the caller still owns it.
func TestSetGlobalValue(t *testing.T) {
	m := newTestVM(t)
	v, err := m.EvalValue(context.Background(), `({ a: 1 })`, EvalGlobal)
	if err != nil {
		t.Fatal(err)
	}
	mustSetGlobal(t, m, "obj", v)
	v.Free()
	evalTrue(t, m, `obj.a === 1`)
	mustSetGlobal(t, m, "undef", Value{})
	evalTrue(t, m, `"undef" in globalThis && undef === undefined`)
}

// Any other Go value converts as an argument of Call does, and the property
// is writable, configurable and not enumerable, as a built-in is.
func TestSetGlobalOther(t *testing.T) {
	m := newTestVM(t)
	mustSetGlobal(t, m, "n", 42)
	mustSetGlobal(t, m, "s", "x")
	mustSetGlobal(t, m, "nothing", nil)
	mustSetGlobal(t, m, "conf", map[string]any{"b": []int{1, 2}})
	evalTrue(t, m, `n === 42 && s === "x" && nothing === null && conf.b[1] === 2`)
	evalTrue(t, m, `(({ writable, configurable, enumerable }) => writable && configurable && !enumerable)(Object.getOwnPropertyDescriptor(globalThis, "n"))`)
	evalTrue(t, m, `!Object.keys(globalThis).includes("s")`)
	if err := m.SetGlobal("ch", make(chan int)); err == nil {
		t.Error("SetGlobal of a channel returned no error")
	}
}

// SetGlobal replaces a configurable property, and keeps one that is not, with
// an error.
func TestSetGlobalReplace(t *testing.T) {
	m := newTestVM(t)
	mustSetGlobal(t, m, "x", 1)
	mustSetGlobal(t, m, "x", func() string { return "f" })
	evalTrue(t, m, `x() === "f"`)
	mustSetGlobal(t, m, "Array", 5)
	evalTrue(t, m, `Array === 5`)
	if _, err := m.Eval(context.Background(), `var fixed = 1`, EvalGlobal); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"undefined", "NaN", "fixed"} {
		if err := m.SetGlobal(name, 2); err == nil {
			t.Errorf("SetGlobal(%q) of a property that is not configurable returned no error", name)
		}
	}
	evalTrue(t, m, `undefined === void 0 && fixed === 1`)
}

func TestSetGlobalNames(t *testing.T) {
	m := newTestVM(t)
	if err := m.SetGlobal("", 1); err == nil {
		t.Error("SetGlobal of an empty name returned no error")
	}
	if err := m.SetGlobal("a\x00b", 1); err == nil {
		t.Error("SetGlobal of a name with a NUL byte returned no error")
	}
	mustSetGlobal(t, m, "caf\xe9", 3)
	evalTrue(t, m, `globalThis["caf�"] === 3`)
}

func TestSetGlobalClosed(t *testing.T) {
	m, err := NewVM(nil)
	if err != nil {
		t.Fatal(err)
	}
	m.Close()
	if err := m.SetGlobal("x", 1); !errors.Is(err, ErrClosed) {
		t.Errorf("SetGlobal on a closed VM: %v, want ErrClosed", err)
	}
}

// The arguments of Call take a *Builtin and a func(Args) (Value, error), as
// function objects.
func TestCallFuncArgs(t *testing.T) {
	m := newTestVM(t)
	ctx := context.Background()
	r, err := m.Call(ctx, `(f, g) => f(2) + g(3) === 6 + 9`, setGlobalBuiltin, func(a Args) (Value, error) {
		n, _ := a.Number(0)
		return a.VM().NewFloat64(n * n), nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if r != true {
		t.Errorf("got %v", r)
	}
}

// Async(f) as an argument of Call, or the value of SetProperty, is a
// function that returns a promise, as it is for SetGlobal.
func TestCallAsyncArg(t *testing.T) {
	m := newTestVM(t)
	double := Async(func(ctx context.Context, n int) (int, error) { return 2 * n, nil })
	if _, err := m.Call(bg, `(f) => { globalThis.host = {fetch: f} }`, double); err != nil {
		t.Fatal(err)
	}
	obj, err := m.EvalValue(bg, `globalThis.other = {}`, EvalGlobal)
	if err != nil {
		t.Fatal(err)
	}
	defer obj.Free()
	atom, err := m.NewAtom("fetch")
	if err != nil {
		t.Fatal(err)
	}
	if err := m.SetProperty(obj, atom, double); err != nil {
		t.Fatal(err)
	}
	p, err := m.EvalValue(bg, `Promise.all([host.fetch(4), other.fetch(5)]).then(([a, b]) => a === 8 && b === 10)`, EvalGlobal)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Free()
	r, err := m.Await(context.Background(), p)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Free()
	if got, _ := r.Any(); got != true {
		t.Errorf("got %v, want true", got)
	}
}

// handler is a func(Args) (Value, error) under a name of its own, as
// http.HandlerFunc names a handler.
type handler func(Args) (Value, error)

// A func(Args) (Value, error) of a named type runs as the unnamed one, for
// SetGlobal and as an argument of Call.
func TestSetGlobalNamedArgsFunc(t *testing.T) {
	m := newTestVM(t)
	square := handler(func(a Args) (Value, error) {
		n, _ := a.Number(0)
		return a.VM().NewFloat64(n * n), nil
	})
	mustSetGlobal(t, m, "square", square)
	evalTrue(t, m, `square(3) === 9 && square.length === 0`)
	r, err := m.Call(bg, `(f) => f(4) === 16`, square)
	if err != nil || r != true {
		t.Errorf("Call: %v, %v, want true", r, err)
	}
}
