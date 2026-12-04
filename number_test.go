// Copyright (c) 2026 The liustack/beastjs Authors.
// SPDX-License-Identifier: MIT
// Use of this source code is governed by the MIT license in LICENSE at the
// root of this repository.

package beastjs // import "github.com/liustack/beastjs"

import (
	"context"
	"fmt"
	"math"
	"strings"
	"testing"
)

// The integers below are written so that the engine keeps some as int32 and
// others as float64: Go gets a float64 for each, as encoding/json gives one.
var integers = []string{`16`, `32 / 2`, `0.5 * 32`, `2 ** 4`, `new Uint8Array(16).length`, `Math.floor(16.5)`, `Number("16")`, `[1, 2].length * 8`, `Math.round(15.7)`}

// A number given to any is a float64, whatever the engine keeps it as.
func TestNumberAny(t *testing.T) {
	m := newTestVM(t)
	var got []any
	mustSetGlobal(t, m, "take", func(a any, rest ...any) { got = append(append(got, a), rest...) })
	for _, js := range integers {
		r, err := m.Eval(bg, js, EvalGlobal)
		if err != nil {
			t.Fatal(err)
		}
		if r != float64(16) {
			t.Errorf("Eval(%s) is %T %v, want float64 16", js, r, r)
		}
		v, err := m.EvalValue(bg, js, EvalGlobal)
		if err != nil {
			t.Fatal(err)
		}
		if a, err := v.Any(); err != nil || a != float64(16) {
			t.Errorf("Value.Any of %s is %T %v, %v, want float64 16", js, a, a, err)
		}
		v.Free()
		got = nil
		if _, err := m.Eval(bg, "take("+js+", "+js+")", EvalGlobal); err != nil {
			t.Fatal(err)
		}
		if len(got) != 2 || got[0] != float64(16) || got[1] != float64(16) {
			t.Errorf("take(%s, %s) got %#v, want two float64 16", js, js, got)
		}
	}
	for js, want := range map[string]float64{`2 ** 31`: 1 << 31, `-(2 ** 31)`: -1 << 31, `1e21`: 1e21, `-1.5`: -1.5} {
		if r, err := m.Eval(bg, js, EvalGlobal); err != nil || r != want {
			t.Errorf("Eval(%s) is %T %v, %v, want float64 %v", js, r, r, err, want)
		}
	}
	r, err := m.Eval(bg, `-0`, EvalGlobal)
	if f, ok := r.(float64); err != nil || !ok || f != 0 || !math.Signbit(f) {
		t.Errorf("Eval(-0) is %T %v, %v, want float64 -0", r, r, err)
	}
	r, err = m.Eval(bg, `NaN`, EvalGlobal)
	if f, ok := r.(float64); err != nil || !ok || !math.IsNaN(f) {
		t.Errorf("Eval(NaN) is %T %v, %v, want float64 NaN", r, r, err)
	}
}

type tally int

// A parameter of a number type takes a number that fits it, however the
// engine keeps it: an integer type an integer in its range, a float any
// number.
func TestNumberParams(t *testing.T) {
	m := newTestVM(t)
	mustSetGlobal(t, m, "i", func(n int) int { return n })
	mustSetGlobal(t, m, "i8", func(n int8) int8 { return n })
	mustSetGlobal(t, m, "u", func(n uint) uint { return n })
	mustSetGlobal(t, m, "u16", func(n uint16) uint16 { return n })
	mustSetGlobal(t, m, "c", func(n tally) tally { return n })
	mustSetGlobal(t, m, "f", func(x float64) float64 { return x })
	mustSetGlobal(t, m, "f32", func(x float32) float32 { return x })
	mustSetGlobal(t, m, "is", func(n ...int) int { return len(n) })
	for _, js := range integers {
		for _, f := range []string{"i", "i8", "u", "u16", "c", "f", "f32"} {
			evalTrue(t, m, f+"("+js+") === 16")
		}
	}
	for _, js := range []string{
		`i(-0) === 0`, `i(2 ** 40) === 2 ** 40`, `i(-(2 ** 53)) === -(2 ** 53)`,
		`i8(-128) === -128`, `u(2 ** 32) === 2 ** 32`, `u16(65535) === 65535`,
		`f(0.5) === 0.5`, `Object.is(f(-0), -0)`, `Number.isNaN(f(NaN))`, `f(Infinity) === Infinity`,
		`f32(0.5) === 0.5`, `f32(-Infinity) === -Infinity`, `is(1, 2, 0.5 * 32) === 3`,
	} {
		evalTrue(t, m, js)
	}
	for _, c := range []struct{ js, want string }{
		{`i(1.5)`, "calling i: cannot convert argument 1, 1.5, to int"},
		{`i(NaN)`, "calling i: cannot convert argument 1, NaN, to int"},
		{`i(Infinity)`, "calling i: cannot convert argument 1, +Inf, to int"},
		{`i(2 ** 63)`, "calling i: cannot convert argument 1, 9.223372036854776e+18, to int"},
		{`i8(128)`, "calling i8: cannot convert argument 1, 128, to int8"},
		{`u(-1)`, "calling u: cannot convert argument 1, -1, to uint"},
		{`u16(65536)`, "calling u16: cannot convert argument 1, 65536, to uint16"},
		{`c(0.5)`, "calling c: cannot convert argument 1, 0.5, to beastjs.tally"},
		{`f32(1e39)`, "calling f32: cannot convert argument 1, 1e+39, to float32"},
		{`is(1, 2.5)`, "calling is: cannot convert argument 2, 2.5, to int"},
		{`i("16")`, "calling i: cannot assign string to int"},
		{`f(true)`, "calling f: cannot assign bool to float64"},
	} {
		_, err := m.Eval(bg, c.js, EvalGlobal)
		wantError(t, err, "TypeError", c.want)
	}
}

// The arguments of an async function convert as those of any Go function.
func TestNumberAsyncParams(t *testing.T) {
	m := newTestVM(t)
	mustSetGlobal(t, m, "later", Async(func(ctx context.Context, n int, a any) (string, error) {
		return fmt.Sprintf("%d %T", n, a), nil
	}))
	p, err := m.EvalValue(bg, `Promise.all([later(0.5 * 32, 16), later(1.5, 1).catch((e) => e.message)])`, EvalGlobal)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Free()
	r, err := m.Await(context.Background(), p)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Free()
	got, _ := r.Any()
	if s := fmt.Sprint(got); !strings.Contains(s, `"16 float64"`) || !strings.Contains(s, "cannot convert argument 1, 1.5, to int") {
		t.Errorf("got %s", s)
	}
}

// A small whole number, as a count or an index, converts to an any with no
// allocation, as Go keeps small integers: 0 to 255 come from a table.
func TestNumberSmallNoAlloc(t *testing.T) {
	m := newTestVM(t)
	for _, js := range []string{`0`, `42`, `255`} {
		if n := testing.AllocsPerRun(100, func() {
			if _, err := m.Eval(bg, js, EvalGlobal); err != nil {
				t.Fatal(err)
			}
		}); n != 0 {
			t.Errorf("Eval(%s) allocates %v times", js, n)
		}
	}
	for js, want := range map[string]any{`0`: 0.0, `255`: 255.0, `256`: 256.0, `-1`: -1.0} {
		if got, err := m.Eval(bg, js, EvalGlobal); err != nil || got != want {
			t.Errorf("Eval(%s) is %T %v, %v, want %v", js, got, got, err, want)
		}
	}
}

// A small whole number given to a parameter of type any takes no allocation
// of its own, as it took none as an int: a call of func(a, b any) with two
// such numbers allocates no more than the 3 times the call itself does.
func TestNumberSmallParamNoAlloc(t *testing.T) {
	m := newTestVM(t)
	mustSetGlobal(t, m, "fa", func(a, b any) {})
	loop, err := m.EvalValue(bg, `(function () { for (let i = 0; i < 100; i++) fa(1, 255) })`, EvalGlobal)
	if err != nil {
		t.Fatal(err)
	}
	defer loop.Free()
	n := testing.AllocsPerRun(20, func() {
		if _, err := loop.Call(bg, UndefinedValue); err != nil {
			t.Fatal(err)
		}
	})
	if perCall := n / 100; perCall > 3 {
		t.Errorf("a call of func(a, b any) with 1 and 255 allocates %v times, want at most 3", perCall)
	}
}
