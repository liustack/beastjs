// Copyright (c) 2026 The liustack/beastjs Authors.
// SPDX-License-Identifier: MIT
// Use of this source code is governed by the MIT license in LICENSE at the
// root of this repository.

//go:build !beastjs_nointl

package beastjs

import (
	"testing"
)

func TestStateLifetime(t *testing.T) {
	for range 3 {
		vm, err := NewVM(nil)
		if err != nil {
			t.Fatal(err)
		}
		keys, err := vm.Eval(bg, "JSON.stringify(Reflect.ownKeys(globalThis).map(String))", EvalGlobal)
		if err != nil {
			t.Fatal(err)
		}
		state, err := sharedState(vm)
		if err != nil {
			t.Fatal(err)
		}
		state.Free()
		after, err := vm.Eval(bg, "JSON.stringify(Reflect.ownKeys(globalThis).map(String))", EvalGlobal)
		if err != nil || after != keys {
			t.Fatalf("private state exposed: %v %v", after, err)
		}
		if _, err := vm.Eval(bg, "globalThis.globalThis = null", EvalGlobal); err != nil {
			t.Fatal(err)
		}
		vm.GC(bg, FullGC)
		state, err = sharedState(vm)
		if err != nil {
			t.Fatal(err)
		}
		get, err := vm.EvalValue(bg, "s => s.temporal === undefined && s.locale === undefined", EvalGlobal)
		if err != nil {
			t.Fatal(err)
		}
		got, err := get.Call(bg, UndefinedValue, state)
		get.Free()
		state.Free()
		if err != nil || got != true {
			t.Fatalf("state after GC: %v %v", got, err)
		}
		if err := vm.Close(); err != nil {
			t.Fatal(err)
		}
		if _, ok := states.Load(vm); ok {
			t.Fatal("closed VM retained")
		}
	}
}
