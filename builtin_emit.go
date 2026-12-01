// Copyright (c) 2026 The liustack/beastjs Authors.
// SPDX-License-Identifier: MIT
// Use of this source code is governed by the MIT license in LICENSE at the
// root of this repository.

//go:build !beastjs_nointl

package beastjs

import (
	"github.com/liustack/beastjs/internal/vmhook"
)

// The functions here make every string and array a Builtin of intl or
// temporal answers: the other way of the door (builtin_door.go).

// emitEvery is how many elements an array is made of between two checks of
// the call: NewArray checks the call itself as it fills the array, and this
// is for the strings made before it.
const emitEvery = 4096

// emitString is the javascript string of s.
func emitString(vm *VM, s string) (Value, error) { return vm.NewString(s) }

// emitStrings is a javascript array of the strings of l.
func emitStrings(vm *VM, l []string) (Value, error) {
	vals := make([]Value, 0, len(l))
	defer func() { freeAll(vals) }()
	for i, s := range l {
		if i%emitEvery == emitEvery-1 && vmhook.Stop(vm) {
			return UndefinedValue, nil
		}
		v, err := vm.NewString(s)
		if err != nil {
			return Value{}, err
		}
		vals = append(vals, v)
	}
	return vm.NewArray(vals...)
}

// emitUTF16 is the javascript string of the UTF-16 code units u, lone
// surrogates as they are.
func emitUTF16(vm *VM, u []uint16) (Value, error) { return vm.NewStringUTF16(u) }

// emitStringsAs is emitStrings, but element i is the number asInt gives
// for it, where it gives one.
func emitStringsAs(vm *VM, l []string, asInt func(i int, s string) (int, bool)) (Value, error) {
	vals := make([]Value, 0, len(l))
	defer func() { freeAll(vals) }()
	for i, s := range l {
		if i%emitEvery == emitEvery-1 && vmhook.Stop(vm) {
			return UndefinedValue, nil
		}
		if n, ok := asInt(i, s); ok {
			vals = append(vals, vm.NewInt(n))
			continue
		}
		v, err := vm.NewString(s)
		if err != nil {
			return Value{}, err
		}
		vals = append(vals, v)
	}
	return vm.NewArray(vals...)
}

// emitInts is a javascript array of the numbers of l.
func emitInts(vm *VM, l []int) (Value, error) {
	vals := make([]Value, len(l))
	for i, n := range l {
		vals[i] = vm.NewInt(n)
	}
	return vm.NewArray(vals...)
}

// emitValues is a javascript array of vals, made by the functions above or
// numbers, which it borrows as VM.NewArray does.
func emitValues(vm *VM, vals []Value) (Value, error) {
	return vm.NewArray(vals...)
}

// freeAll frees each value of vals. A caller defers it in a closure, so
// that it sees vals as far as it has been filled when the caller returns:
// NewArray borrows the values, and the array holds its own references.
func freeAll(vals []Value) {
	for i := range vals {
		vals[i].Free()
	}
}
