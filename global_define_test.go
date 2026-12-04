// Copyright (c) 2026 The liustack/beastjs Authors.
// SPDX-License-Identifier: MIT
// Use of this source code is governed by the MIT license in LICENSE at the
// root of this repository.

package beastjs // import "github.com/liustack/beastjs"

import "testing"

// Object.defineProperty on a data property of the global object keeps the
// rules of a read-only property: NaN, undefined and a var made read-only take
// no other value, and the writable attribute changes as on any object.
// engine/test/compare/global_define_property.txt is what Node 24 prints for
// engine/test/compare/global_define_property.js.
func TestGlobalDefineProperty(t *testing.T) {
	checkCompareFile(t, "global_define_property")
}

// A let at the top level of a later script over a configurable read-only
// property of the global object leaves the property read-only: the global
// object gets a new variable for it, which keeps is_const. The want is what
// Node 24 prints for the three scripts run one after the other.
func TestGlobalLetOverReadOnlyProperty(t *testing.T) {
	m := newTestVM(t)
	for _, src := range []string{
		"Object.defineProperty(globalThis, 'lx', { value: 1, configurable: true })",
		"let lx = 2",
	} {
		if _, err := m.Eval(bg, src, EvalGlobal); err != nil {
			t.Fatal(err)
		}
	}
	got, err := m.Eval(bg, `var out = []
function show(name, f) {
  var r
  try { r = f() } catch (e) { r = 'throws ' + e.name }
  out.push(name + ': ' + (typeof r === 'string' ? r : JSON.stringify(r)))
}
show('sloppy write', () => { globalThis.lx = 9; return globalThis.lx })
show('strict write', () => { 'use strict'; globalThis.lx = 10; return globalThis.lx })
show('Reflect.set', () => Reflect.set(globalThis, 'lx', 11))
show('descriptor', () => JSON.stringify(Object.getOwnPropertyDescriptor(globalThis, 'lx')))
show('binding', () => lx)
show('made writable', () => { Object.defineProperty(globalThis, 'lx', { writable: true }); globalThis.lx = 12; return [globalThis.lx, lx] })
out.join('\n')`, EvalGlobal)
	if err != nil {
		t.Fatal(err)
	}
	want := `sloppy write: 1
strict write: throws TypeError
Reflect.set: false
descriptor: {"value":1,"writable":false,"enumerable":false,"configurable":true}
binding: 2
made writable: [12,2]`
	if got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}
