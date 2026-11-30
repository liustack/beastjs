// Copyright (c) 2026 The liustack/beastjs Authors.
// SPDX-License-Identifier: MIT
// Use of this source code is governed by the MIT license in LICENSE at the
// root of this repository.
//
// What Register runs on a VM: it takes the built-ins url.js uses, before any
// code of the page runs, and returns, in an array with no prototype, the two
// functions Register gives the engine to make URL and URLSearchParams the
// first time a script touches either, the function that puts one of them
// in place at once, for a VM where the engine cannot wait, and the object
// both put them on, globalThis as Register found it (url.go).
// The first of them to run loads url.js, through the load Builtin, which
// answers the function url.js is and the Builtins it takes, and both answer
// from what that function made. A load that fails, for want of memory or stack
// or at an interrupt, leaves nothing made, and the next touch loads again.

(function (load) {
	'use strict';

	// The built-ins are read from the global object, which Register passes
	// as this, not by their names, which a let or class of the page may have
	// taken. What it defines goes on globalThis.
	const g = globalThis;
	const {Object, Reflect, Array, String, TypeError, RangeError, Symbol} = this;
	const {defineProperty, getPrototypeOf, setPrototypeOf} = Object;
	const P = {
		__proto__: null,
		apply: Reflect.apply,
		ownKeys: Reflect.ownKeys,
		defineProperty: defineProperty,
		getOwnPropertyDescriptor: Object.getOwnPropertyDescriptor,
		setPrototypeOf: setPrototypeOf,
		String: String,
		TypeError: TypeError,
		RangeError: RangeError,
		Symbol: Symbol,
		toWellFormed: String.prototype.toWellFormed,
		indexOf: String.prototype.indexOf,
		slice: String.prototype.slice,
		arrayPrototype: Array.prototype,
		iteratorPrototype: getPrototypeOf(getPrototypeOf([][Symbol.iterator]()))
	};
	let made;

	function make() {
		if (made === undefined) {
			const l = load();
			made = l[0](P, l[1], l[2], l[3], l[4], l[5]);
		}
		return made;
	}

	return setPrototypeOf([
		function () {
			return make()[0];
		},
		function () {
			return make()[1];
		},
		function (i) {
			defineProperty(g, i === 0 ? 'URL' : 'URLSearchParams', {__proto__: null, value: make()[i], writable: true, enumerable: false, configurable: true});
		},
		g
	], null);
})
