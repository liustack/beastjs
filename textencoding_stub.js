// Copyright (c) 2026 The liustack/beastjs Authors.
// SPDX-License-Identifier: MIT
// Use of this source code is governed by the MIT license in LICENSE at the
// root of this repository.
//
// What NewVM runs on a VM: it takes the built-ins textencoding.js uses,
// before any code of the page runs, and returns, in an array with no
// prototype, the two functions NewVM gives the engine to make TextEncoder and
// TextDecoder the first time a script touches either (textencoding.go).
// The first of them to run loads textencoding.js, as url_stub.js does with
// url.js: a load that fails leaves nothing made, and the next touch loads
// again.

(function (load) {
	'use strict';

	// The built-ins are read from the global object, which NewVM passes
	// as this, not by their names, which a let or class of the page may have
	// taken.
	const {Object, Reflect, String, TypeError, RangeError, Symbol} = this;
	const {ArrayBuffer, SharedArrayBuffer, DataView, Uint8Array} = this;
	const {getOwnPropertyDescriptor, getPrototypeOf, setPrototypeOf} = Object;
	const getter = (o, k) => getOwnPropertyDescriptor(o, k).get;
	const bytes = Uint8Array.prototype, typedArray = getPrototypeOf(bytes);
	const buffer = ArrayBuffer.prototype, shared = SharedArrayBuffer.prototype;
	const view = DataView.prototype;
	const P = {
		__proto__: null,
		apply: Reflect.apply,
		ownKeys: Reflect.ownKeys,
		defineProperty: Object.defineProperty,
		setPrototypeOf: setPrototypeOf,
		String: String,
		TypeError: TypeError,
		RangeError: RangeError,
		toStringTag: Symbol.toStringTag,
		toWellFormed: String.prototype.toWellFormed,
		toLowerCase: String.prototype.toLowerCase,
		slice: String.prototype.slice,
		Uint8Array: Uint8Array,
		fromBase64: Uint8Array.fromBase64,
		toBase64: bytes.toBase64,
		setFromBase64: bytes.setFromBase64,
		isView: ArrayBuffer.isView,
		viewName: getter(typedArray, Symbol.toStringTag),
		arrayBuffer: getter(typedArray, 'buffer'),
		arrayOffset: getter(typedArray, 'byteOffset'),
		arrayLength: getter(typedArray, 'byteLength'),
		viewBuffer: getter(view, 'buffer'),
		viewOffset: getter(view, 'byteOffset'),
		viewLength: getter(view, 'byteLength'),
		bufferLength: getter(buffer, 'byteLength'),
		resizable: getter(buffer, 'resizable'),
		sharedLength: getter(shared, 'byteLength'),
		growable: getter(shared, 'growable')
	};
	let made;

	function make() {
		if (made === undefined) {
			const l = load();
			made = l[0](P, l[1], l[2], l[3]);
		}
		return made;
	}

	return setPrototypeOf([
		function () {
			return make()[0];
		},
		function () {
			return make()[1];
		}
	], null);
})
