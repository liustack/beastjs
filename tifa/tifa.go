// Copyright (c) 2026 The liustack/beastjs Authors.
// SPDX-License-Identifier: MIT
// Use of this source code is governed by the MIT license in LICENSE at the
// root of this repository.

// Package tifa gives a [beastjs.VM] what tifa (github.com/liustack/tifa)
// gives each VM of its pool before it runs a bundle, beyond what
// [beastjs.NewVM] gives every VM (URL, Intl and Temporal among it): the
// functions named __tifa_* that the bundles tifa builds ask for.
//
// The package serves tifa and nothing else. Its names, the globals it
// defines and what they do are those tifa's bundles and its host script
// use, and they change when tifa's use of them changes, with no promise to
// other programs. The functions of the engine that do the work of hot
// functions of React and emotion are here, and not in the API of package
// beastjs, as only the bundles tifa builds call them.
//
// beastjs is made for tifa, so tifa, the beastjs command and the program that
// measures tifa's pages (internal/measure/pages) all set a VM up with
// [Register], and what a VM of each has is the same.
//
// The functions named __tifa_* are those of [Hooks]:
//
//   - __tifa_random_bytes__(n): n bytes from crypto/rand, 0 to 65536, in
//     base64. The bundle's crypto.getRandomValues and crypto.randomUUID read
//     them.
//   - __tifa_murmur2__(s): the hash of @emotion/hash of the string s, by
//     a function of the engine written in C, or undefined for anything else,
//     which emotion then hashes in javascript.
//   - __tifa_escape(text): text escaped for HTML as escapeTextForBrowser of
//     React DOM's string renderer escapes it, the argument made a string as
//     in "" + text.
//   - __tifa_copy_props(config, props, hasOwnProperty, clone): the loop with
//     which React's createElement and cloneElement copy the keys of config
//     into props. It answers false, having changed nothing, where it cannot
//     be sure to do what the loop does, and the bundle runs the loop.
//   - __tifa_start_tag(target, props, type, formatContext, hasOwnProperty,
//     decline, mode) and __tifa_end_tag(tag): the start tag React DOM's server
//     renderer writes in pushStartGenericElement, pushSelfClosing and the
//     cases "input" and "style" of pushStartInstance, and the end tag of
//     endChunkForTag. The start tag function returns decline, having changed
//     nothing, where it cannot be sure to write what React writes.
//   - __tifa_async_context__: an object with get and set, the async context
//     of the VM ([beastjs.AsyncContextBuiltins]), which the AsyncLocalStorage
//     of tifa's host script keeps its stores in.
//
// The functions of murmur2, escape, copy props and the tags are written in C
// inside the engine. Their full rules are in escape.go, copyprops.go,
// tags.go and murmur2.go of package beastjs.
//
// The host script of a bundle takes __tifa_random_bytes__ and
// __tifa_async_context__ and deletes them from the global object before any
// code of the app runs. The others stay.
//
// What stays in tifa: the memory limit, the call depth and the eval timeout
// of a VM, the checks of tifa dev and of its emit check build, the bundle and
// the collections between renders.
package tifa

import (
	"fmt"

	"github.com/liustack/beastjs"
	"github.com/liustack/beastjs/internal/tifahook"
)

// hooks are the globals of Hooks with the function that defines each, in the
// order Register defines them, which is tifa's.
var hooks = [...]struct {
	name     string
	register func(*beastjs.VM) error
}{
	{"__tifa_random_bytes__", registerRandom},
	{"__tifa_murmur2__", registerHash},
	{"__tifa_escape", func(vm *beastjs.VM) error { return tifahook.EscapeText(vm, "__tifa_escape") }},
	{"__tifa_copy_props", func(vm *beastjs.VM) error { return tifahook.CopyProps(vm, "__tifa_copy_props") }},
	{"__tifa_start_tag", func(vm *beastjs.VM) error { return tifahook.StartTag(vm, "__tifa_start_tag") }},
	{"__tifa_end_tag", func(vm *beastjs.VM) error { return tifahook.EndTag(vm, "__tifa_end_tag") }},
	{"__tifa_async_context__", registerAsyncContext},
}

// Hooks returns the names of the globals named __tifa_* that Register
// defines, in the order it defines them. Each is a function, but for
// __tifa_async_context__, an object with the functions get and set.
func Hooks() []string {
	names := make([]string, len(hooks))
	for i, h := range hooks {
		names[i] = h.name
	}
	return names
}

// Register sets vm up as tifa sets up each VM of its pool: it defines the
// globals of [Hooks], in their order. Call it before the bundle runs.
//
// Register is for a new VM, once. When a global fails, vm keeps those
// defined before it: close it. It takes a VM, where
// [github.com/liustack/beastjs/fmt.Register] takes an object to put fmt on,
// because tifa's bundles look for these functions on the global object
// alone.
func Register(vm *beastjs.VM) error {
	for _, h := range hooks {
		if err := h.register(vm); err != nil {
			return fmt.Errorf("tifa: %s: %w", h.name, err)
		}
	}
	return nil
}

// RegisterHook defines on vm the one global of [Hooks] named name, as
// Register defines it. It is for a VM that is to have only some of them,
// such as a test of one, or a measurement that leaves the others out on
// purpose.
func RegisterHook(vm *beastjs.VM, name string) error {
	for _, h := range hooks {
		if h.name == name {
			if err := h.register(vm); err != nil {
				return fmt.Errorf("tifa: %s: %w", name, err)
			}
			return nil
		}
	}
	return fmt.Errorf("tifa: no hook %q", name)
}
