// Copyright (c) 2026 The liustack/beastjs Authors.
// SPDX-License-Identifier: MIT
// Use of this source code is governed by the MIT license in LICENSE at the
// root of this repository.

package beastjs // import "github.com/liustack/beastjs"

var (
	getAsyncContext = NewBuiltin("getAsyncContext", 0, func(a Args) (Value, error) {
		return Value{vm: a.vm, v: a.vm.jsGetAsyncContext()}, nil
	})
	setAsyncContext = NewBuiltin("setAsyncContext", 1, func(a Args) (Value, error) {
		a.vm.jsSetAsyncContext(a.arg(0))
		return UndefinedValue, nil
	})
)

// AsyncContextBuiltins returns the two Builtins that read and set the async
// context of the VM that calls them: get() returns it, undefined when there
// is none, and set(context) sets it to context when it is an object, and to
// none for any other value. Give them to javascript with [VM.SetGlobal] or
// as arguments of [VM.Call]. Each call returns the same two.
//
// The async context is an object that promise jobs keep: a reaction, what
// then, catch, finally and await register, runs with the context the VM had
// when it was registered, and the VM gets back the context it had when the
// reaction ends. That is what an AsyncLocalStorage needs to follow an async
// function across await, and what V8 keeps for Node as the continuation
// preserved embedder data. A VM starts with no context, and promises then
// cost what they did before it.
//
// A call that a stop ends, the eval timeout, the end of the context of the
// call or running out of memory, gives the VM back the context it started
// with, which a finally the stop skipped would have put back, as
// AsyncLocalStorage.run does.
//
// The context is an object or none. An AsyncLocalStorage keeps the stores of
// each of its instances in the object, as a Map from the instance to its
// store, and makes a new object for each run, so the object of a context is
// not changed once it is set.
func AsyncContextBuiltins() (get, set *Builtin) {
	return getAsyncContext, setAsyncContext
}
