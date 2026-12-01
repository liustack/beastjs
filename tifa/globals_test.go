// Copyright (c) 2026 The liustack/beastjs Authors.
// SPDX-License-Identifier: MIT
// Use of this source code is governed by the MIT license in LICENSE at the
// root of this repository.

package tifa

import (
	"os"
	"strings"
	"testing"

	"github.com/liustack/beastjs"
	"github.com/liustack/beastjs/intl"
	"github.com/liustack/beastjs/temporal"
	"github.com/liustack/beastjs/url"
)

// describeScript lists, without naming any of them as a variable, the own
// keys of the global object and of the prototypes whose methods Intl and
// Temporal replace, in order, and the property of each name that url, intl
// and temporal give: data or accessor, its attributes, and the type, name and
// length of its value.
const describeScript = `(function () {
	var out = '';
	function name(k) { return typeof k === 'symbol' ? 'Symbol(' + k.description + ')' : k; }
	function desc(o, k) {
		var d = Object.getOwnPropertyDescriptor(o, k);
		if (d === undefined) return 'none';
		if ('value' in d) {
			var s = 'data ' + (d.writable ? 'W' : '-') + (d.enumerable ? 'E' : '-') + (d.configurable ? 'C' : '-') + ' ' + typeof d.value;
			if (typeof d.value === 'function') s += ' ' + JSON.stringify(d.value.name) + ' ' + d.value.length;
			return s;
		}
		return 'accessor ' + (d.enumerable ? 'E' : '-') + (d.configurable ? 'C' : '-') +
			' get ' + (d.get ? JSON.stringify(d.get.name) + ' ' + d.get.length : 'none') +
			' set ' + (d.set ? JSON.stringify(d.set.name) + ' ' + d.set.length : 'none');
	}
	var targets = [
		['globalThis', globalThis, ['URL', 'URLSearchParams', 'Intl', 'Temporal']],
		['Date.prototype', Date.prototype, ['toLocaleString', 'toLocaleDateString', 'toLocaleTimeString', 'toTemporalInstant']],
		['Number.prototype', Number.prototype, ['toLocaleString']],
		['BigInt.prototype', BigInt.prototype, ['toLocaleString']],
		['String.prototype', String.prototype, ['localeCompare', 'toLocaleUpperCase', 'toLocaleLowerCase']]
	];
	for (var i = 0; i < targets.length; i++) {
		out += targets[i][0] + ' keys ' + Reflect.ownKeys(targets[i][1]).map(name).join(' ') + '\n';
	}
	for (var i = 0; i < targets.length; i++) {
		for (var j = 0; j < targets[i][2].length; j++) {
			out += targets[i][0] + '.' + targets[i][2][j] + ' ' + desc(targets[i][1], targets[i][2][j]) + '\n';
		}
	}
	return out;
})()`

// TestGlobals pins what a page sees of the globals that url, intl and
// temporal give and of the methods they replace: the order of the keys,
// whether each is data or an accessor, its attributes, the name and length
// of its function, before a page uses any of them, after typeof and after a
// first use. Each case registers what its name says on a new VM.
func TestGlobals(t *testing.T) {
	cases := []struct {
		name     string
		register func(*beastjs.VM) error
	}{
		{"bare", func(*beastjs.VM) error { return nil }},
		{"url", func(vm *beastjs.VM) error { return url.Register(vm) }},
		{"intl", func(vm *beastjs.VM) error { return intl.Register(vm) }},
		{"temporal", func(vm *beastjs.VM) error { return temporal.Register(vm) }},
		{"tifa", Register},
	}
	var got strings.Builder
	for _, c := range cases {
		vm := newVM(t)
		if err := c.register(vm); err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		step := func(label, js string) {
			got.WriteString("== " + c.name + " " + label + "\n")
			got.WriteString(eval(t, vm, js).(string))
		}
		step("new", describeScript)
		step("described", describeScript)
		step("typeof", `['URL', 'URLSearchParams', 'Intl', 'Temporal'].map(function (n) { return n + ' ' + (0, eval)('typeof ' + n); }).join('\n') + '\n' +
			String(typeof URL) + ' ' + String(typeof Intl) + ' ' + String(typeof Temporal) + '\n'`)
		step("after typeof", describeScript)
		step("used", `[typeof URL === 'function' ? new URL('/a?b=1', 'http://x.test/').href : '-',
			typeof Intl === 'object' ? new Intl.NumberFormat('de-DE').format(1234.5) : '-',
			typeof Temporal === 'object' ? String(Temporal.PlainDate.from('2026-12-01')) : '-',
			(1234.5).toLocaleString(), 'a'.localeCompare('b'), typeof Date.prototype.toTemporalInstant].join(' ') + '\n'`)
		step("after use", describeScript)
	}
	if os.Getenv("UPDATE_GLOBALS") != "" {
		if err := os.WriteFile("testdata/globals.txt", []byte(got.String()), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile("testdata/globals.txt")
	if err != nil {
		t.Fatal(err)
	}
	if got.String() != string(want) {
		t.Errorf("the globals differ from testdata/globals.txt:\n%s", lineDiff(string(want), got.String()))
	}
}

// lineDiff lists the lines of got that are not those of want at the same
// place, with the line of want, up to 40 of them.
func lineDiff(want, got string) string {
	w, g := strings.Split(want, "\n"), strings.Split(got, "\n")
	var b strings.Builder
	n := 0
	for i := 0; i < max(len(w), len(g)) && n < 40; i++ {
		var wl, gl string
		if i < len(w) {
			wl = w[i]
		}
		if i < len(g) {
			gl = g[i]
		}
		if wl != gl {
			b.WriteString("want: " + wl + "\n got: " + gl + "\n")
			n++
		}
	}
	return b.String()
}

// TestRegisterAfterLetBindings checks that url, intl and temporal read the
// built-ins their Register takes from the global object: a let of the page
// that took their names before Register changes nothing they do.
func TestRegisterAfterLetBindings(t *testing.T) {
	vm, err := beastjs.NewVM()
	if err != nil {
		t.Fatal(err)
	}
	defer vm.Close()
	if _, err := vm.Eval(`let Reflect = null, Object = null, JSON = null, String = null, Number = null, Error = null,
		TypeError = null, RangeError = null, Symbol = null, Array = null, Function = null, Date = null, BigInt = null, Math = null; 'ok'`, beastjs.EvalGlobal); err != nil {
		t.Fatal(err)
	}
	if err := url.Register(vm); err != nil {
		t.Fatalf("url: %v", err)
	}
	if err := intl.Register(vm, intl.TimeZone("UTC")); err != nil {
		t.Fatalf("intl: %v", err)
	}
	if err := temporal.Register(vm); err != nil {
		t.Fatalf("temporal: %v", err)
	}
	const probe = `[new globalThis.URL('http://h/a').pathname, new Intl.NumberFormat('de').format(1234.5),
		new globalThis.Date(0).toLocaleDateString('en', {timeZone: 'UTC'}), Temporal.PlainDate.from('2024-01-05').add({days: 1}).toString()].join(' ')`
	v, err := vm.Eval(probe, beastjs.EvalGlobal)
	if err != nil {
		t.Fatal(err)
	}
	if want := "/a 1.234,5 1/1/1970 2024-01-06"; v != want {
		t.Fatalf("got %q, want %q", v, want)
	}
}
