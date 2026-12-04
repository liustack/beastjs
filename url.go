// Copyright (c) 2026 The liustack/beastjs Authors.
// SPDX-License-Identifier: MIT
// Use of this source code is governed by the MIT license in LICENSE at the
// root of this repository.

package beastjs

// URL and URLSearchParams, as the URL standard (https://url.spec.whatwg.org/)
// defines them, with the parsing done in Go, which NewVM gives every VM.
// QuickJS has neither. A bundle that needs them, such as a router that
// resolves links with new URL(path, base) on every render, carries a
// polyfill, which costs 40 to 90 µs a URL on this engine, where this one
// takes about 4 µs. A polyfill that tests for a native URL first, as core-js
// does, then does not install itself.
//
// The parser is internal/whatwgurl, which follows the standard of 2026 and
// passes the web-platform-tests URL data (see docs/internals/changes/url.md
// for the cases it does not). Hosts are processed by IDNA with Unicode 17
// tables. URL.createObjectURL and URL.revokeObjectURL are not there, as the
// VM has no Blob.
//
// No string longer than 65,536 UTF-16 code units goes from a script into Go,
// and none comes back, so that what Go does for a call is over in a few
// milliseconds and its memory is known before it starts. Within that, the
// eval timeout and the end of the context of the call end the script at the next call of Go, which
// looks at the stop flag as it starts, and a call checks the room under the
// memory limit for what Go may take before it reads a string. A URL, and the
// list of a URLSearchParams, are javascript objects: Go keeps nothing of them
// between calls, but for the last base each VM parsed and the last record it
// made, at most 3.5 KiB a VM. docs/internals/changes/url.md has the details.
//
// The classes are made the first time a script touches URL or
// URLSearchParams (JS_DefineLazyProperty), so a VM that never does pays
// only for the two names. A script sees no difference: the two are data
// properties of the global object, with the attributes of the built-ins of
// a browser. A first touch that runs out of memory or stack, or that the
// eval timeout or the end of the context of the call ends, fails as any call does, and the next touch
// makes them.

import (
	"context"
	_ "embed"
	"errors"
	"strconv"

	"github.com/liustack/beastjs/internal/whatwgurl"
)

//go:embed url.js
var urlShim string

//go:embed url_stub.js
var urlStub string

// urlScript is url.js and urlStubScript url_stub.js, each compiled once per
// process and loaded into every VM from one copy (builtinScript).
var (
	urlScript     = builtinScript{Src: &urlShim}
	urlStubScript = builtinScript{Src: &urlStub}
)

// urlGlobals are the names installURL puts on the global object, in the
// order of what url_stub.js returns.
var urlGlobals = [2]string{"URL", "URLSearchParams"}

// installURL puts URL and URLSearchParams on global, the global object of m,
// before any code of a page runs, each made at its first touch. url_stub.js
// takes then the built-ins the code of URL uses, so that a page changing
// Array.prototype, Object.prototype, String.prototype and the like
// afterwards changes nothing URL does.
func (m *VM) installURL(global Value) error {
	f, err := urlStubScript.Load(m)
	if err != nil {
		return err
	}
	defer f.Free()
	load, err := m.NewBuiltinFunction(urlLoadBuiltin)
	if err != nil {
		return err
	}
	defer load.Free()
	fns, err := f.CallValue(context.Background(), global, load)
	if err != nil {
		return err
	}
	defer fns.Free()
	for i, name := range urlGlobals {
		maker, err := urlItem(m, fns, i)
		if err != nil {
			return err
		}
		lazy, err := m.defineLazy(global, name, maker)
		maker.Free()
		if err != nil {
			return err
		}
		if !lazy {
			// The global object of a new VM is ordinary and extensible,
			// and has neither name.
			return errors.New("beastjs: internal error: " + name + " could not be defined on a new VM")
		}
	}
	return nil
}

// urlItem is the i-th element of the array a, which url_stub.js returned.
func urlItem(vm *VM, a Value, i int) (Value, error) {
	idx, err := vm.NewAtom(strconv.Itoa(i))
	if err != nil {
		return Value{}, err
	}
	return a.GetPropertyValue(idx)
}

// urlLoadBuiltin loads url.js on the VM of its call, for url_stub.js, and returns
// in an array the function url.js is and the five Builtins it is a function
// of, after the built-ins url_stub.js took. url.js calls no code of the page, so
// no load starts while another one of the same VM runs.
var urlLoadBuiltin = newCheckedBuiltin("load", 0, func(a Args) (Value, error) {
	vm := a.VM()
	// The tables of the normalization that IDNA uses are built once per
	// process, here and not in the first call of a script that needs them,
	// which would allocate them outside what the room of its VM was checked
	// for.
	whatwgurl.Warm()
	if h := urlLoadHook; h != nil {
		h()
	}
	vals := make([]Value, 0, 1+len(urlBridge))
	defer func() {
		for i := range vals {
			vals[i].Free()
		}
	}()
	g, err := urlScript.Load(vm)
	if err != nil {
		return Value{}, err
	}
	vals = append(vals, g)
	// One state and one close function a VM, however often a load is tried:
	// one that failed in url.js keeps the state, which what url.js made
	// before it failed may still call, until the VM closes.
	if _, had := urlStates.LoadOrStore(vm, &urlVMState{}); !had {
		vm.OnClose(func() { urlStates.Delete(vm) })
	}
	for _, b := range urlBridge {
		v, err := vm.NewBuiltinFunction(b)
		if err != nil {
			return Value{}, err
		}
		vals = append(vals, v)
	}
	return vm.NewArray(vals...)
})

// urlLoadHook, when a test sets it, is called for each load of url.js.
var urlLoadHook func()
