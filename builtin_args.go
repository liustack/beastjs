// Copyright (c) 2026 The liustack/beastjs Authors.
// SPDX-License-Identifier: MIT
// Use of this source code is governed by the MIT license in LICENSE at the
// root of this repository.

package beastjs

import (
	"unsafe"

	"github.com/liustack/beastjs/internal/hostmem"
	"github.com/liustack/beastjs/internal/vmhook"
)

// The Builtins of the Intl and Temporal shims are made with newCheckedBuiltin and
// read their string arguments through an argDoor (builtin_door.go), which reads them
// with argString and argWTF8, which stop the Builtin when the string cannot be
// read.
//
// Reading a string can fail: a rope, a string kept as the pieces it was
// joined from, has to be joined first, which takes memory under the VM's
// limit and can be interrupted. Args.String then returns ok false, as it does
// for an argument that is not a string, and leaves the uncatchable error
// pending, which ends the call whatever the Builtin returns. A Builtin that
// took the empty string for the argument and went on could do work for
// nothing, or fail an invariant of its own and panic, which would go on in
// the Go code that called javascript. So argString and argWTF8 panic with
// stopped instead, and the Builtin's function, made by newCheckedBuiltin, returns
// at once. A Builtin reads its arguments, and makes its last call of checkStop,
// before it makes a Value, so that the panic leaves none behind.
//
// A loop whose length a script controls, such as one over the locales of a
// list, calls checkStop every so often, which stops the Builtin the same way
// once the end of the context of the call or the eval timeout asked the call to end. Its caller holds
// no lock then.

// stopped is what argString and argWTF8 panic with when an argument that is a
// string could not be read, and checkStop when the call is to end.
type stopped struct{}

// newCheckedBuiltin is NewBuiltin, for a function fn that reads its string
// arguments with argString and argWTF8: when one fails, the Builtin returns at
// once, and the call ends with the pending error.
func newCheckedBuiltin(name string, length int, fn func(Args) (Value, error)) *Builtin {
	return NewBuiltin(name, length, func(a Args) (v Value, err error) {
		defer func() {
			switch p := recover(); p.(type) {
			case nil:
			case stopped:
				// The error is pending (see Args.String).
				v, err = UndefinedValue, nil
			case tooLong:
				// The door refused an argument longer than its cap.
				v, err = Value{}, p.(tooLong).error()
			default:
				panic(p)
			}
		}()
		return fn(a)
	})
}

// takeMem is vmhook.Take, for a function given to newCheckedBuiltin: n zero elements
// of T, which give gives back, a Go allocation below hostmem.BlockMin bytes,
// else a block outside Go's heap, the one the VM keeps or one mapped from
// the OS. The Builtin stops when the call is to stop or the OS refuses the
// memory.
func takeMem[T hostmem.Elem](vm *VM, n int) (s []T, give func()) {
	if !hostmem.Mapped[T](n) {
		return make([]T, n), func() {}
	}
	var t T
	p, give, ok := vmhook.Take(vm, n*int(unsafe.Sizeof(t)))
	if !ok {
		panic(stopped{})
	}
	return unsafe.Slice((*T)(p), n), give
}

// argString is a.String(i), for a function given to newCheckedBuiltin.
func argString(a Args, i int) (string, bool) {
	s, ok := a.String(i)
	if !ok && failed(a, i) {
		panic(stopped{})
	}
	return s, ok
}

// argWTF8 is a.WTF8(i), for a function given to newCheckedBuiltin.
func argWTF8(a Args, i int) (string, bool) {
	s, ok := a.WTF8(i)
	if !ok && failed(a, i) {
		panic(stopped{})
	}
	return s, ok
}

// failed reports whether argument i of a, which Args.String or Args.WTF8 did
// not read, is a string they failed to read: it is none of the other values
// the shims pass, and the error that ends the call is pending.
func failed(a Args, i int) bool {
	if i >= a.Len() || a.Value(i).IsUndefined() {
		return false
	}
	if _, ok := a.Number(i); ok {
		return false
	}
	if _, ok := a.Bool(i); ok {
		return false
	}
	return vmhook.Stop(a.VM())
}

// checkStop stops the Builtin, as a failed read does, when vmhook.Stop says that
// the call is to end, for a function given to newCheckedBuiltin.
func checkStop(vm *VM) {
	if vmhook.Stop(vm) {
		panic(stopped{})
	}
}

// stopOutOfMemory stops the Builtin with the out of memory error, for work in
// Go the OS refused memory to, for a function given to newCheckedBuiltin.
func stopOutOfMemory(vm *VM) {
	vmhook.OutOfMemory(vm)
	panic(stopped{})
}

// checkRoom stops the Builtin with the out of memory error when the VM has no
// room for n bytes more under its memory limit, for work in Go that holds
// n bytes for a while, for a function given to newCheckedBuiltin.
func checkRoom(vm *VM, n int64) {
	if room := vmhook.Room(vm); room >= 0 && n > room {
		vmhook.OutOfMemory(vm)
		panic(stopped{})
	}
}
