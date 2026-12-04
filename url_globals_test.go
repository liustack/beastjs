// Copyright (c) 2026 The liustack/beastjs Authors.
// SPDX-License-Identifier: MIT
// Use of this source code is governed by the MIT license in LICENSE at the
// root of this repository.

// The counts of the globals take Intl and Temporal in.

//go:build !beastjs_nointl

package beastjs

import (
	"fmt"
	"os"
	"strings"
	"testing"
)

// globalsPrelude is evaluated on each VM of TestURLGlobals first: desc names
// a property of the global object without reading it, as a page would see
// it in a descriptor.
const globalsPrelude = `function desc(k) {
	var d = Object.getOwnPropertyDescriptor(globalThis, k);
	if (d === undefined) return 'none';
	if ('value' in d) {
		return 'data ' + (d.writable ? 'W' : '-') + (d.enumerable ? 'E' : '-') + (d.configurable ? 'C' : '-') + ' ' +
			(typeof d.value === 'function' ? 'function ' + d.value.name : String(d.value));
	}
	return 'accessor ' + (d.enumerable ? 'E' : '-') + (d.configurable ? 'C' : '-');
}
function at(k) { return Object.getOwnPropertyNames(globalThis).indexOf(k); }
var startURL = at('URL'), startSP = at('URLSearchParams');
'ok'`

// TestURLGlobals pins what a page sees of URL and URLSearchParams on the global
// object when the first thing it does to them is something other than
// calling them: delete, assign or define them, declare a variable of the
// same name, freeze the global object, change the built-ins url.js uses, or
// read them through with or a descriptor. Each case runs its scripts on a
// new VM, in order, and testdata/globals.txt holds what each gave.
func TestURLGlobals(t *testing.T) {
	cases := []struct {
		name    string
		scripts []string
	}{
		{"descriptor first", []string{
			`desc('URL') + ' / ' + desc('URLSearchParams')`,
			`[at('URL') === startURL, at('URLSearchParams') === startSP, Object.getOwnPropertyDescriptor(globalThis, 'URL').value === URL].join()`,
		}},
		{"keys first", []string{
			`Object.keys(globalThis).indexOf('URL') + ' ' + ('URL' in globalThis) + ' ' + globalThis.hasOwnProperty('URLSearchParams')`,
			`desc('URL')`,
		}},
		{"descriptors of all", []string{
			`var all = Object.getOwnPropertyDescriptors(globalThis); typeof all.URL.value + ' ' + all.URL.writable + all.URL.enumerable + all.URL.configurable + ' ' + (all.URLSearchParams.value === URLSearchParams)`,
		}},
		{"delete", []string{
			`delete globalThis.URL`,
			`typeof URL + ' ' + desc('URL') + ' ' + at('URL')`,
			`new URLSearchParams('a=1&b=2').get('b') + ' ' + at('URLSearchParams')`,
		}},
		{"delete both", []string{
			`(delete globalThis.URLSearchParams) + ' ' + (delete globalThis.URL)`,
			`typeof URL + ' ' + typeof URLSearchParams + ' ' + Object.getOwnPropertyNames(globalThis).length`,
		}},
		{"assign", []string{
			`URL = 5; String(URL) + ' ' + desc('URL') + ' ' + (at('URL') === startURL)`,
			`new URLSearchParams('a=1').toString()`,
		}},
		{"assign strict", []string{
			`'use strict'; URLSearchParams = 'x'; URLSearchParams + ' ' + desc('URLSearchParams')`,
			`new URL('http://a.test/?q=1').searchParams.get('q') + ' ' + (new URL('http://a/').searchParams instanceof Object)`,
		}},
		{"define", []string{
			`Object.defineProperty(globalThis, 'URL', {value: 1}); desc('URL')`,
			`Object.defineProperty(globalThis, 'URLSearchParams', {enumerable: true}); desc('URLSearchParams')`,
		}},
		{"define accessor", []string{
			`Object.defineProperty(globalThis, 'URL', {get() { return 7; }, configurable: true}); desc('URL') + ' ' + URL`,
		}},
		{"freeze", []string{
			`Object.freeze(globalThis); desc('URL') + ' / ' + desc('URLSearchParams')`,
			`new URL('b', 'http://a.test/x/').href`,
			`(function () { 'use strict'; try { URL = 1; return 'no error'; } catch (e) { return e.name; } })()`,
		}},
		{"seal", []string{
			`Object.seal(globalThis); desc('URL') + ' ' + Object.isSealed(globalThis) + ' ' + Object.isFrozen(globalThis)`,
		}},
		{"prevent extensions", []string{
			`Object.preventExtensions(globalThis); typeof URL + ' ' + desc('URLSearchParams')`,
		}},
		{"is frozen", []string{
			`Object.isFrozen(globalThis) + ' ' + Object.isSealed(globalThis) + ' ' + desc('URL')`,
		}},
		{"var", []string{
			`var URL = 3; String(URL) + ' ' + desc('URL')`,
		}},
		{"var without value", []string{
			`var URLSearchParams; typeof URLSearchParams + ' ' + desc('URLSearchParams')`,
		}},
		{"function declaration", []string{
			`function URL() { return 1; } typeof URL + ' ' + desc('URL') + ' ' + (at('URL') === startURL)`,
		}},
		{"let", []string{
			`let URL = 3; String(URL) + ' ' + typeof globalThis.URL + ' ' + desc('URL')`,
		}},
		{"class", []string{
			`class URLSearchParams {} typeof URLSearchParams + ' ' + (globalThis.URLSearchParams === URLSearchParams) + ' ' + desc('URLSearchParams')`,
		}},
		{"with", []string{
			`with (globalThis) { typeof URL + ' ' + typeof URLSearchParams }`,
		}},
		{"identity", []string{
			`var a = globalThis.URL; var b = URL; String(a === b) + ' ' + (a.prototype.constructor === a) + ' ' + (new URL('http://a/').searchParams instanceof URLSearchParams)`,
			`[Object.prototype.toString.call(new URL('http://a/')), Object.prototype.toString.call(new URLSearchParams()), String(URL), String(URLSearchParams.prototype.get)].join(' | ')`,
			`Reflect.ownKeys(URL).map(String).join() + ' / ' + Reflect.ownKeys(URLSearchParams.prototype).map(String).join()`,
		}},
		{"errors first", []string{
			`try { URL.parse(); } catch (e) { e.name + ': ' + e.message }`,
			`try { new URL('nope'); } catch (e) { e.name + ': ' + e.message }`,
			`try { URLSearchParams(); } catch (e) { e.name + ': ' + e.message }`,
		}},
		{"tampered built-ins first", []string{
			`var dp = Object.defineProperty;
			Object.defineProperty = function () { throw new Error('page defineProperty'); };
			Object.setPrototypeOf = function () { throw new Error('page setPrototypeOf'); };
			Object.getPrototypeOf = function () { throw new Error('page getPrototypeOf'); };
			Reflect.ownKeys = function () { throw new Error('page ownKeys'); };
			Reflect.apply = function () { throw new Error('page apply'); };
			String.prototype.indexOf = function () { throw new Error('page indexOf'); };
			String.prototype.slice = function () { throw new Error('page slice'); };
			String.prototype.toWellFormed = function () { throw new Error('page toWellFormed'); };
			Array.prototype.push = function () { throw new Error('page push'); };
			dp(Array.prototype, '0', {set() { throw new Error('page index'); }, configurable: true});
			dp(Object.prototype, 'value', {get() { throw new Error('page value'); }, configurable: true});
			globalThis.TypeError = function () { return {name: 'page TypeError'}; };
			Symbol.iterator; 'ok'`,
			`var sp = new URLSearchParams('b=2&a=1'); sp.sort(); sp.append('c', '3'); sp.toString() + ' ' + [...sp.keys()].length`,
			`var u = new URL('http://h.test/p?x=1#f'); u.pathname = 'q'; u.href + ' ' + u.searchParams.get('x') + ' ' + URL.canParse('a:b')`,
			`try { new URL('nope'); } catch (e) { e.name + ' ' + (e instanceof Error) }`,
		}},
	}
	var got strings.Builder
	for _, c := range cases {
		vm := newURLVM(t)
		got.WriteString("== " + c.name + "\n")
		urlEvalString(t, vm, globalsPrelude)
		for _, s := range c.scripts {
			v, err := vm.Eval(bg, s, 0)
			if err != nil {
				got.WriteString("error " + err.Error() + "\n")
				continue
			}
			got.WriteString(fmt.Sprint(v) + "\n")
		}
	}
	if os.Getenv("UPDATE_GLOBALS") != "" {
		if err := os.WriteFile("testdata/url/globals.txt", []byte(got.String()), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if want := readFile(t, "testdata/url/globals.txt"); got.String() != want {
		t.Errorf("got\n%s\nwant (testdata/url/globals.txt)\n%s", got.String(), want)
	}
}
