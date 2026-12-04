// Copyright (c) 2026 The liustack/beastjs Authors.
// SPDX-License-Identifier: MIT
// Use of this source code is governed by the MIT license in LICENSE at the
// root of this repository.

package beastjs // import "github.com/liustack/beastjs"

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
)

// Value.Get and Value.GetValue read a property by its name, Value.Set writes
// one, as javascript does.
func TestValueGetSet(t *testing.T) {
	m := newTestVM(t)
	obj, err := m.EvalValue(bg, `({ n: 1, s: 'x', o: { a: [1, 2] }, f(x) { return x + this.n }, get g() { return this.n * 10 } })`)
	if err != nil {
		t.Fatal(err)
	}
	defer obj.Free()
	for _, c := range []struct {
		name string
		want any
	}{
		{"n", 1.0},
		{"s", "x"},
		{"g", 10.0},
		{"missing", Undefined{}},
	} {
		if got, err := obj.Get(c.name); err != nil || !sameGo(got, c.want) {
			t.Errorf("Get(%q) = %s, %v, want %s", c.name, show(got), err, show(c.want))
		}
	}
	if got, err := obj.Get("o"); err != nil || fmt.Sprint(got) != `{"a":[1,2]}` {
		t.Errorf("Get(o) = %s, %v", show(got), err)
	}
	f, err := obj.GetValue("f")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Free()
	if got, err := f.Call(bg, obj, 41); err != nil || got != 42.0 {
		t.Fatalf("f.Call = %v, %v", got, err)
	}

	// A Go value converts as an argument of Call does, and a Value is
	// borrowed: it stays the caller's.
	if err := obj.Set("n", 5); err != nil {
		t.Fatal(err)
	}
	inner, err := m.EvalValue(bg, `({ k: 'v' })`)
	if err != nil {
		t.Fatal(err)
	}
	if err := obj.Set("inner", inner); err != nil {
		t.Fatal(err)
	}
	if got, err := inner.Get("k"); err != nil || got != "v" {
		t.Fatalf("the Value given to Set: %v, %v", got, err)
	}
	inner.Free()
	if err := obj.Set("list", []int{1, 2}); err != nil {
		t.Fatal(err)
	}
	if got, err := m.Call(bg, `o => [o.n, o.g, o.inner.k, o.list.length].join()`, obj); err != nil || got != "5,50,v,2" {
		t.Fatalf("after Set: %v, %v", got, err)
	}
}

// What javascript throws is the error: a getter, a setter, a write to a
// frozen object, as in strict code, and a Proxy that refuses it.
func TestValueGetSetThrows(t *testing.T) {
	m := newTestVM(t)
	obj, err := m.EvalValue(bg, `({
		get bad() { throw new RangeError('in the getter') },
		set bad(v) { throw new RangeError('in the setter ' + v) },
		frozen: Object.freeze({ a: 1 }),
		proxy: new Proxy({}, { set() { return false } }),
	})`)
	if err != nil {
		t.Fatal(err)
	}
	defer obj.Free()
	if _, err := obj.Get("bad"); err == nil || !strings.Contains(err.Error(), "RangeError: in the getter") {
		t.Errorf("Get(bad): %v", err)
	}
	if _, err := obj.GetValue("bad"); err == nil || !strings.Contains(err.Error(), "RangeError: in the getter") {
		t.Errorf("GetValue(bad): %v", err)
	}
	if err := obj.Set("bad", 1); err == nil || !strings.Contains(err.Error(), "RangeError: in the setter 1") {
		t.Errorf("Set(bad): %v", err)
	}
	for _, name := range []string{"frozen", "proxy"} {
		o, err := obj.GetValue(name)
		if err != nil {
			t.Fatal(err)
		}
		if err := o.Set("a", 2); err == nil || !strings.Contains(err.Error(), "TypeError") {
			t.Errorf("Set on %s: %v, want a TypeError", name, err)
		}
		o.Free()
	}
	// A primitive has properties to read, and none to write in strict code.
	s, err := m.EvalValue(bg, `'abc'`)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Free()
	if got, err := s.Get("length"); err != nil || got != 3.0 {
		t.Errorf("Get(length) of a string: %v, %v", got, err)
	}
	if err := s.Set("x", 1); err == nil || !strings.Contains(err.Error(), "TypeError") {
		t.Errorf("Set on a string: %v, want a TypeError", err)
	}
}

// Names are any Go strings: invalid UTF-8 is U+FFFD a byte, as for every
// string, and a long name works.
func TestValueGetSetNames(t *testing.T) {
	m := newTestVM(t)
	obj, err := m.NewObject()
	if err != nil {
		t.Fatal(err)
	}
	defer obj.Free()
	long := strings.Repeat("k", 100_000)
	for _, name := range []string{"", "0", "é", "a\xffb", long} {
		if err := obj.Set(name, len(name)); err != nil {
			t.Fatalf("Set(%.20q): %v", name, err)
		}
		if got, err := obj.Get(name); err != nil || got != float64(len(name)) {
			t.Fatalf("Get(%.20q) = %v, %v", name, got, err)
		}
	}
	if got, err := m.Call(bg, `o => [o['a�b'], o[0], o['k'.repeat(100000)]].join()`, obj); err != nil || got != "3,1,100000" {
		t.Fatalf("got %v, %v", got, err)
	}
}

// The names Get and Set make are let go of once they return: reading many
// names leaves no atom behind.
func TestValueGetSetFreesNames(t *testing.T) {
	m := newTestVM(t)
	obj, err := m.NewObject()
	if err != nil {
		t.Fatal(err)
	}
	defer obj.Free()
	if err := m.GC(bg, FullGC); err != nil {
		t.Fatal(err)
	}
	before := m.MemoryUsage().AtomCount
	for i := range 10_000 {
		if _, err := obj.Get(fmt.Sprintf("name%d", i)); err != nil {
			t.Fatal(err)
		}
	}
	if err := m.GC(bg, FullGC); err != nil {
		t.Fatal(err)
	}
	if after := m.MemoryUsage().AtomCount; after > before+100 {
		t.Fatalf("%d atoms before, %d after reading 10000 names", before, after)
	}
}

// A Value of no VM has no property, and a Value of another VM is no value
// to set.
func TestValueGetSetMisuse(t *testing.T) {
	m := newTestVM(t)
	other := newTestVM(t)
	if _, err := UndefinedValue.Get("x"); err == nil {
		t.Error("Get of UndefinedValue: no error")
	}
	if _, err := (Value{}).GetValue("x"); err == nil {
		t.Error("GetValue of the zero Value: no error")
	}
	if err := UndefinedValue.Set("x", 1); err == nil {
		t.Error("Set of UndefinedValue: no error")
	}
	obj, err := m.NewObject()
	if err != nil {
		t.Fatal(err)
	}
	// Close frees obj.
	foreign, err := other.NewObject()
	if err != nil {
		t.Fatal(err)
	}
	defer foreign.Free()
	if err := obj.Set("x", foreign); !errors.Is(err, errForeignValue) {
		t.Errorf("Set of a Value of another VM: %v", err)
	}
	if err := m.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := obj.Get("x"); !errors.Is(err, ErrClosed) {
		t.Errorf("Get after Close: %v, want ErrClosed", err)
	}
}

// A Go function Set puts on an object is named as the property, as SetGlobal
// names one: its name and the frames of its errors say so.
func TestValueSetNamesGoFunctions(t *testing.T) {
	m := newTestVM(t)
	obj, err := m.NewObject()
	if err != nil {
		t.Fatal(err)
	}
	defer obj.Free()
	if err := obj.Set("fail", func(a Args) (Value, error) {
		return Value{}, &Error{Name: "RangeError", Message: "no"}
	}); err != nil {
		t.Fatal(err)
	}
	if err := obj.Set("load", Async(func(ctx context.Context) (int, error) { return 1, nil })); err != nil {
		t.Fatal(err)
	}
	if err := obj.Set("é\xff", func(a Args) (Value, error) { return UndefinedValue, nil }); err != nil {
		t.Fatal(err)
	}
	got, err := m.Call(bg, `o => [o.fail.name, o.load.name, o['é�'].name].join()`, obj)
	if err != nil || got != "fail,load,é�" {
		t.Fatalf("names: %q, %v", got, err)
	}
	_, err = m.Call(bg, `o => o.fail()`, obj)
	var e *Error
	if !errors.As(err, &e) || !strings.Contains(e.Stack, "at fail") {
		t.Fatalf("the stack of its error: %v", err)
	}
}
