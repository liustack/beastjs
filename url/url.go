// Copyright (c) 2026 The liustack/beastjs Authors.
// SPDX-License-Identifier: MIT
// Use of this source code is governed by the MIT license in LICENSE at the
// root of this repository.

// Package url gives a [beastjs.VM] the globals URL and URLSearchParams, as
// the URL standard (https://url.spec.whatwg.org/) defines them, with the
// parsing done in Go.
//
// QuickJS has neither. A bundle that needs them, such as a router that
// resolves links with new URL(path, base) on every render, carries a
// polyfill, which costs 40 to 90 µs a URL on this engine. With [Register] the
// same call takes about 4 µs. A polyfill that tests for a native URL first,
// as core-js does, then does not install itself.
//
// What a script can use is the whole of the standard: the constructor with
// and without a base, URL.canParse and URL.parse, every getter and setter of
// URL, searchParams linked to the URL both ways, toString and toJSON, and
// URLSearchParams with its constructor forms (a string, a sequence of pairs,
// a record), append, delete and has with an optional value, get, getAll, set,
// sort, forEach, the iterators, toString and size.
//
// The parser is internal/whatwgurl, which follows the standard of 2026 and
// passes the web-platform-tests URL data (see docs/internals/changes/url.md for
// the list of cases it does not). Hosts are processed by IDNA with Unicode
// 17 tables.
//
// # Limits
//
// No string longer than 65,536 UTF-16 code units (its length in javascript)
// goes from a script into Go, and none comes back, so that what Go does for a
// call is over in a few milliseconds and its memory is known before it starts:
//
//   - new URL throws a TypeError, URL.parse is null and URL.canParse false for
//     an input or a base longer than that, as given, before spaces are trimmed,
//     and for one whose href would be longer than that (the href is the input
//     percent-encoded, so 7,281 CJK characters in a path make one too long);
//   - a setter leaves the URL as it was when the value is longer than that or
//     the href would be, and the href setter throws a TypeError;
//   - the host of a special scheme (http, https, ws, wss, ftp, file), which
//     IDNA processes, is not a host when it is not ASCII and longer than 1,024
//     units after percent-decoding, or once IDNA maps it, or once it is
//     normalized, and the host of another scheme, which IDNA does not process,
//     has no limit but the href's;
//   - a name or a value of a query string longer than that, as written, when it
//     has a + or a %, and one whose encoding would be longer than that, is a
//     RangeError, of the constructor of URLSearchParams and of toString;
//   - append, delete, set and sort of the searchParams of a URL throw a
//     RangeError, and change neither the list nor the URL, when the href would
//     be longer than that.
//
// Within these, the eval timeout and [beastjs.VM.Interrupt] end the script at
// the next call of Go, which looks at the stop flag as it starts, or at the
// engine's next poll, whichever comes first, and a call checks the room under the
// memory limit ([beastjs.VM.SetMemoryLimit]) for what Go may take before it
// reads a string, and ends with the out of memory error when it does not fit.
// The lists of URLSearchParams are split, sorted and walked in javascript, under
// the engine's own checks. A URL, and the list of a URLSearchParams, are
// javascript objects: they take their memory from the VM and give it back with
// the garbage collector. Go keeps nothing of them between calls, but for the
// last base each VM parsed and the last record it made, at most 3.5 KiB a VM,
// until the VM closes, and for the buffer in which package beastjs converts a
// long string, which holds the bytes of the last one it read, at most 192 KiB
// through this package, until the next one (see docs/internals/changes/url.md).
//
// # Differences from a browser
//
// URL.createObjectURL and URL.revokeObjectURL are not there, as the VM has no
// Blob. The messages of the TypeErrors are worded differently, though the
// errors are the same. A punycode label of more than 1024 characters is
// refused, as golang.org/x/net/idna refuses it.
package url // import "github.com/liustack/beastjs/url"

import (
	_ "embed"
	"errors"
	"strconv"
	"sync/atomic"

	"github.com/liustack/beastjs"
	"github.com/liustack/beastjs/internal/intlhook"
	"github.com/liustack/beastjs/internal/vmhook"
	"github.com/liustack/beastjs/internal/whatwgurl"
)

//go:embed url.js
var shim string

//go:embed stub.js
var stub string

// script is url.js and stubScript stub.js, each compiled once per process
// and loaded into every VM from one copy (intlhook.Script).
var (
	script     = intlhook.Script{Src: &shim}
	stubScript = intlhook.Script{Src: &stub}
)

type config struct{}

// An Option configures [Register]. There is none yet: the type is here so
// that Register has the shape of intl.Register and temporal.Register.
type Option func(*config)

// registration is what Register keeps on a VM (vmhook.Begin), from before it
// changes the VM: whether it finished. done is set at the end, and a
// second Register reads it without holding the VM.
type registration struct {
	done atomic.Bool
}

const pkgPath = "github.com/liustack/beastjs/url"

// globals are the names Register puts on the global object, in the order of
// what stub.js returns.
var globals = [2]string{"URL", "URLSearchParams"}

// Register installs URL and URLSearchParams on vm's global object. See the
// package documentation for what they do and what they do not.
//
// Call it on every VM that is to have them, before any code of the page runs
// on vm: it takes then the built-ins its code uses, so that a page changing
// Array.prototype, Object.prototype, String.prototype and the like afterwards
// changes nothing URL does. A script that replaces the global URL, or a
// member of URL.prototype, replaces it for itself and nothing else.
//
// The classes are made the first time a script touches URL or
// URLSearchParams, so a VM that never does pays only for the two names. A
// script sees no difference: the two are data properties of the global
// object from Register on, with the attributes of the built-ins of a
// browser. A first touch that runs out of memory or stack, or that the eval
// timeout or Interrupt ends, fails as any call does, and the next touch makes
// them. When the page has already given either name a value of its own, or
// closed the global object to new properties, Register makes the classes at
// once and puts them in place, or fails as defining the property fails.
//
// A second Register on the same VM changes nothing and returns nil, unless
// the first one failed: then it returns an error. Nothing has to be
// released: vm.Close does it all.
func Register(vm *beastjs.VM, opts ...Option) error {
	// The tables of the normalization that IDNA uses are built once per process,
	// here and not in the first call of a script that needs them, which would
	// allocate them outside what the room of its VM was checked for.
	whatwgurl.Warm()
	c := &config{}
	for _, o := range opts {
		o(c)
	}
	code, err := stubScript.Bytecode()
	if err != nil {
		return err
	}
	// Of two Registers of one VM only one finds it new (Begin). From here on
	// a failure may leave part of URL in place.
	r := &registration{}
	if had, _ := vmhook.Begin(vm, pkgPath, r).(*registration); had != nil {
		if !had.done.Load() {
			return errors.New("url: a Register of this VM failed before, and may have left part of URL in place: use a new VM")
		}
		return nil
	}
	f, err := vm.EvalSharedBytecodeValue(code)
	if err != nil {
		return err
	}
	defer f.Free()
	load, err := vm.NewBuiltinFunction(loadBuiltin)
	if err != nil {
		return err
	}
	defer load.Free()
	global := vm.GlobalObject()
	defer global.Free()
	fns, err := f.CallValue(global, load)
	if err != nil {
		return err
	}
	defer fns.Free()
	target, err := item(vm, fns, len(globals)+1)
	if err != nil {
		return err
	}
	defer target.Free()
	for i, name := range globals {
		if err := define(vm, fns, target, i, name); err != nil {
			return err
		}
	}
	r.done.Store(true)
	return nil
}

// define puts name in place on target, the globalThis stub.js found, made by
// the i-th function of fns (stub.js) on first touch, or at once by the
// function after them when the engine cannot wait: target already has the
// property, takes no new ones, or is no ordinary object.
func define(vm *beastjs.VM, fns, target beastjs.Value, i int, name string) error {
	maker, err := item(vm, fns, i)
	if err != nil {
		return err
	}
	defer maker.Free()
	lazy, err := vmhook.DefineLazy(vm, target, name, maker)
	if err != nil || lazy {
		return err
	}
	install, err := item(vm, fns, len(globals))
	if err != nil {
		return err
	}
	defer install.Free()
	_, err = install.Call(beastjs.UndefinedValue, i)
	return err
}

// item is the i-th element of the array a, which stub.js returned.
func item(vm *beastjs.VM, a beastjs.Value, i int) (beastjs.Value, error) {
	idx, err := vm.NewAtom(strconv.Itoa(i))
	if err != nil {
		return beastjs.Value{}, err
	}
	return a.GetPropertyValue(idx)
}

// loadBuiltin loads url.js on the VM of its call, for stub.js, and returns
// in an array the function url.js is and the five Builtins it is a function
// of, after the built-ins stub.js took. url.js calls no code of the page, so
// no load starts while another one of the same VM runs.
var loadBuiltin = intlhook.NewBuiltin("load", 0, func(a beastjs.Args) (beastjs.Value, error) {
	vm := a.VM()
	if h := loadHook; h != nil {
		h()
	}
	vals := make([]beastjs.Value, 0, 1+len(bridge))
	defer func() {
		for i := range vals {
			vals[i].Free()
		}
	}()
	g, err := script.Load(vm)
	if err != nil {
		return beastjs.Value{}, err
	}
	vals = append(vals, g)
	// One state and one close function a VM, however often a load is tried:
	// one that failed in url.js keeps the state, which what url.js made
	// before it failed may still call, until the VM closes.
	if _, had := states.LoadOrStore(vm, &vmState{}); !had {
		vm.OnClose(func() { states.Delete(vm) })
	}
	for _, b := range bridge {
		v, err := vm.NewBuiltinFunction(b)
		if err != nil {
			return beastjs.Value{}, err
		}
		vals = append(vals, v)
	}
	return vm.NewArray(vals...)
})

// loadHook, when a test sets it, is called for each load of url.js.
var loadHook func()
