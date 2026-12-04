// Copyright (c) 2026 The liustack/beastjs Authors.
// SPDX-License-Identifier: MIT
// Use of this source code is governed by the MIT license in LICENSE at the
// root of this repository.

package beastjs // import "github.com/liustack/beastjs"

import (
	"errors"
	"strings"
	"testing"
)

// A VM without Intl (a build with the tag beastjs_nointl) throws a TypeError
// that names the tag from each method of ECMA-402 given a locale or options,
// which it would otherwise ignore and format in its own way.
func TestLocalesWithoutIntlThrow(t *testing.T) {
	m := newBareTestVM(t)
	for _, js := range []string{
		`new Date(0).toLocaleString('zh-CN', {timeZone: 'Asia/Shanghai'})`,
		`new Date(0).toLocaleString(undefined, {timeZone: 'Asia/Shanghai'})`,
		`new Date(0).toLocaleDateString('de')`,
		`new Date(0).toLocaleTimeString('de')`,
		`new Date(NaN).toLocaleString('de')`,
		`(1234.5).toLocaleString('de-DE')`,
		`(1234.5).toLocaleString(undefined, {maximumFractionDigits: 0})`,
		`(12n).toLocaleString('de')`,
		`(12n).toLocaleString(undefined, {})`,
		`'a'.localeCompare('ä', 'sv')`,
		`'a'.localeCompare('b', undefined, {sensitivity: 'base'})`,
		`'i'.toLocaleUpperCase('tr')`,
		`'I'.toLocaleLowerCase(['tr'])`,
		`[1234.5].toLocaleString('de')`,
		`[].toLocaleString(undefined, {})`,
		`new Float64Array([1.5]).toLocaleString('de')`,
		`Number.prototype.toLocaleString.call(1, 'de')`,
		`Array.prototype.toLocaleString.call({length: 0}, 'de')`,
		`'i'.toLocaleUpperCase(null)`,
	} {
		_, err := m.Eval(bg, js, EvalGlobal)
		var e *Error
		if !errors.As(err, &e) || e.Name != "TypeError" || !strings.Contains(e.Message, "beastjs_nointl") {
			t.Errorf("%s: got %v, want a TypeError that names the tag beastjs_nointl", js, err)
		}
	}
}

// The same methods with no locale and no options work as before, and keep
// their names and lengths. Only the arguments of the call count: those past
// the ones a method takes, and properties a prototype has, do not.
func TestNoLocalesWithoutIntl(t *testing.T) {
	m := newBareTestVM(t)
	for _, c := range [][2]string{
		{`new Date(0).toLocaleString()`, "01/01/1970, 12:00:00 AM"},
		{`new Date(0).toLocaleString(undefined, undefined)`, "01/01/1970, 12:00:00 AM"},
		{`new Date(0).toLocaleDateString()`, "01/01/1970"},
		{`new Date(0).toLocaleTimeString()`, "12:00:00 AM"},
		{`(1234.5).toLocaleString()`, "1234.5"},
		{`(12n).toLocaleString()`, "12"},
		{`(-12n).toLocaleString(undefined)`, "-12"},
		{`String('a'.localeCompare('b') < 0)`, "true"},
		{`String('a'.localeCompare('b', undefined, undefined) < 0)`, "true"},
		{`'i'.toLocaleUpperCase()`, "I"},
		{`'i'.toLocaleUpperCase(undefined, {})`, "I"},
		{`'I'.toLocaleLowerCase()`, "i"},
		{`[1.5, 'x'].toLocaleString()`, "1.5,x"},
		{`new Int8Array([1, 2]).toLocaleString()`, "1,2"},
		{`({}).toLocaleString()`, "[object Object]"},
		{`Object.prototype[0] = 'de'; Object.prototype[1] = {}; const r = [1, 2n, new Date(0)].toLocaleString() + ' ' + 'a'.localeCompare('a'); delete Object.prototype[0]; delete Object.prototype[1]; r`, "1,2,01/01/1970, 12:00:00 AM 0"},
		{`Number.prototype.toLocaleString.name + Number.prototype.toLocaleString.length`, "toLocaleString0"},
		{`BigInt.prototype.toLocaleString.name + BigInt.prototype.toLocaleString.length`, "toLocaleString0"},
		{`String.prototype.localeCompare.name + String.prototype.localeCompare.length`, "localeCompare1"},
		{`String(Object.getOwnPropertyDescriptor(Date.prototype, 'toLocaleString').enumerable)`, "false"},
		{`try { BigInt.prototype.toLocaleString.call(1) } catch (e) { e.name }`, "TypeError"},
	} {
		if got := evalString(t, m, c[0]); got != c[1] {
			t.Errorf("%s: got %q, want %q", c[0], got, c[1])
		}
	}
}

// A VM without Intl nests the toLocaleString of arrays as deep as a VM that
// ignores a locale: the check adds no call.
func TestLocalesWithoutIntlDepth(t *testing.T) {
	const deepest = `
		var ok = (d) => { let a = []; for (let i = 0; i < d; i++) a = [a]; try { a.toLocaleString(); return true } catch (e) { return false } }
		var lo = 1, hi = 2
		while (ok(hi)) { lo = hi; hi *= 2 }
		while (hi - lo > 1) { const mid = (lo + hi) >> 1; if (ok(mid)) lo = mid; else hi = mid }
		String(lo)`
	depth := func(mode int) string {
		m := newTestVM(t)
		m.jsSetLocaleArgs(mode)
		m.setMaxStackSize(300)
		return evalString(t, m, deepest)
	}
	if drop, refuse := depth(localeArgsDrop), depth(localeArgsRefuse); refuse != drop {
		t.Fatalf("nested arrays: %s levels without Intl, %s ignoring locales", refuse, drop)
	}
}

// On a VM with Intl the methods of the engine that Intl replaced, which only
// a reference kept from before reaches, throw for a locale too, and the
// toLocaleString of arrays passes it on.
func TestEngineLocaleMethodsWithIntl(t *testing.T) {
	m := newBareTestVM(t)
	m.jsSetLocaleArgs(localeArgsPass)
	for _, js := range []string{
		`Number.prototype.toLocaleString.call(1, 'de')`,
		`Date.prototype.toLocaleTimeString.call(new Date(0), undefined, {})`,
		`String.prototype.localeCompare.call('a', 'b', 'de')`,
		`String.prototype.toLocaleLowerCase.call('I', 'tr')`,
	} {
		_, err := m.Eval(bg, js, EvalGlobal)
		var e *Error
		if !errors.As(err, &e) || e.Name != "TypeError" || !strings.Contains(e.Message, "Intl replaced") {
			t.Errorf("%s: got %v, want a TypeError that says Intl replaced it", js, err)
		}
	}
	if got := evalString(t, m, `[{toLocaleString: (l) => l}].toLocaleString('de') + ' ' + (1.5).toLocaleString()`); got != "de 1.5" {
		t.Errorf("got %q, want %q", got, "de 1.5")
	}
}
