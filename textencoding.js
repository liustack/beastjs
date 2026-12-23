// Copyright (c) 2026 The liustack/beastjs Authors.
// SPDX-License-Identifier: MIT
// Use of this source code is governed by the MIT license in LICENSE at the
// root of this repository.
//
// The javascript half of TextEncoder and TextDecoder, as the Encoding standard
// (https://encoding.spec.whatwg.org/#api) defines them, for UTF-8, and for
// windows-1252 in a TextDecoder. Go turns text into UTF-8 and back, and the
// bytes of windows-1252 into text (textencoding_bridge.go), a piece of at most
// 48 KiB of UTF-8 a call, and the loops over the pieces are here, where the
// polls and the memory limit of the engine hold them. The bytes go between a
// Uint8Array and Go as base64: the engine's own functions of Uint8Array read
// and write it, and no function of the engine that Go calls gives it the
// address of the bytes of an ArrayBuffer.
//
// It evaluates to a function of the built-ins textencoding_stub.js took and
// the three Builtins, which makes both classes and returns them in an array
// with no prototype. It uses only what a page cannot change, as url.js does
// (see the comment there).

(function (P, rawEncode, rawEncodeInto, rawDecode) {
	'use strict';

	const {apply, ownKeys, defineProperty, setPrototypeOf} = P;
	const {String, TypeError, RangeError, Uint8Array, toStringTag} = P;
	const {toWellFormed, toLowerCase, slice, fromBase64, toBase64, setFromBase64} = P;
	const {isView, viewName, arrayBuffer, arrayOffset, arrayLength} = P;
	const {viewBuffer, viewOffset, viewLength, bufferLength, resizable, sharedLength, growable} = P;
	const noArgs = [];

	// The most bytes of UTF-8 a call of Go takes (textPiece in
	// textencoding_bridge.go).
	const PIECE = 49152;
	// The bits of the last argument of rawDecode: throw at bytes that are not
	// UTF-8, keep a byte order mark, no more bytes come, and the bytes are
	// windows-1252, where each is a character and the first three bits change
	// nothing.
	const FATAL = 1, KEEP_BOM = 2, LAST = 4, WINDOWS_1252 = 8;
	// The state of a stream between two calls of rawDecode is a number: the
	// bytes of a character that is not whole yet, how many they are, and
	// STARTED once the stream gave a character. This is a stream that started
	// and has no such bytes, and the state after an answer that is a string.
	const STARTED = 1 << 26;

	function isObject(v) {
		return (typeof v === 'object' && v !== null) || typeof v === 'function';
	}

	// toStr is ToString, which throws for a Symbol where String() names it.
	function toStr(v) {
		if (typeof v === 'string') {
			return v;
		}
		if (typeof v === 'symbol') {
			throw new TypeError('Cannot convert a Symbol value to a string');
		}
		return String(v);
	}

	// isDictionary reports whether v, an argument that is a dictionary of
	// options, has options to read.
	function isDictionary(v, what) {
		if (v === undefined || v === null) {
			return false;
		}
		if (!isObject(v)) {
			throw new TypeError(what + ': The provided value is not an object.');
		}
		return true;
	}

	// checkFixed throws for what is not an ArrayBuffer or a SharedArrayBuffer,
	// and for one that can change its length: WebIDL gives the latter only to
	// an argument that says it takes one, and none here does.
	function checkFixed(buffer, what) {
		let r;
		try {
			r = apply(resizable, buffer, noArgs);
		} catch {
			try {
				r = apply(growable, buffer, noArgs);
			} catch {
				throw new TypeError(what + ": parameter 1 is not of type 'ArrayBuffer', 'SharedArrayBuffer' or 'ArrayBufferView'.");
			}
		}
		if (r) {
			throw new TypeError(what + ': The buffer must not be resizable or growable.');
		}
	}

	// lengthOf is the length of a buffer in bytes, 0 for a detached one.
	function lengthOf(buffer) {
		try {
			return apply(bufferLength, buffer, noArgs);
		} catch {
			return apply(sharedLength, buffer, noArgs);
		}
	}

	// fill writes the UTF-8 of s, from its start, to the room bytes of buffer
	// at offset, as many whole characters as fit.
	function fill(s, buffer, offset, room) {
		const n = s.length;
		let read = 0, written = 0;
		while (read < n) {
			// The UTF-8 in base64, and how many units and bytes it is.
			const r = rawEncodeInto(s, read, room - written);
			if (r[1] === 0) {
				break;
			}
			apply(setFromBase64, new Uint8Array(buffer, offset + written, r[2]), [r[0]]);
			read += r[1];
			written += r[2];
		}
		return {read: read, written: written};
	}

	class TextEncoder {
		#made = true;

		get encoding() {
			this.#made;
			return 'utf-8';
		}

		encode(input = undefined) {
			this.#made;
			// toWellFormed makes one flat string of it, and U+FFFD of each lone
			// surrogate.
			const s = input === undefined ? '' : apply(toWellFormed, toStr(input), noArgs);
			if (s === '') {
				return new Uint8Array(0);
			}
			// Its UTF-8 in base64, or the length of its UTF-8 when it is more
			// than one piece.
			const r = rawEncode(s);
			if (typeof r === 'string') {
				return apply(fromBase64, Uint8Array, [r]);
			}
			const out = new Uint8Array(r);
			fill(s, apply(arrayBuffer, out, noArgs), 0, r);
			return out;
		}

		encodeInto(source, destination) {
			this.#made;
			const what = "Failed to execute 'encodeInto' on 'TextEncoder'";
			if (arguments.length < 2) {
				throw new TypeError(what + ': 2 arguments required, but only ' + arguments.length + ' present.');
			}
			const s = apply(toWellFormed, toStr(source), noArgs);
			if (!isObject(destination) || !isView(destination) || apply(viewName, destination, noArgs) !== 'Uint8Array') {
				throw new TypeError(what + ": parameter 2 is not of type 'Uint8Array'.");
			}
			const buffer = apply(arrayBuffer, destination, noArgs);
			checkFixed(buffer, what);
			return fill(s, buffer, apply(arrayOffset, destination, noArgs), apply(arrayLength, destination, noArgs));
		}
	}

	// encodingOf is 0 when label names UTF-8, WINDOWS_1252 when it names
	// windows-1252 and -1 otherwise: the labels of the standard for the two, in
	// any case, with ASCII whitespace around.
	function encodingOf(label) {
		let start = 0, end = label.length;
		while (start < end && isSpace(label[start])) {
			start++;
		}
		while (end > start && isSpace(label[end - 1])) {
			end--;
		}
		// The longest label of the two is unicode-1-1-utf-8.
		if (end - start > 17) {
			return -1;
		}
		switch (apply(toLowerCase, apply(slice, label, [start, end]), noArgs)) {
		case 'unicode-1-1-utf-8':
		case 'unicode11utf8':
		case 'unicode20utf8':
		case 'utf-8':
		case 'utf8':
		case 'x-unicode20utf8':
			return 0;
		case 'ansi_x3.4-1968':
		case 'ascii':
		case 'cp1252':
		case 'cp819':
		case 'csisolatin1':
		case 'ibm819':
		case 'iso-8859-1':
		case 'iso-ir-100':
		case 'iso8859-1':
		case 'iso88591':
		case 'iso_8859-1':
		case 'iso_8859-1:1987':
		case 'l1':
		case 'latin1':
		case 'us-ascii':
		case 'windows-1252':
		case 'x-cp1252':
			return WINDOWS_1252;
		}
		return -1;
	}

	function isSpace(c) {
		return c === ' ' || c === '\t' || c === '\n' || c === '\f' || c === '\r';
	}

	class TextDecoder {
		// The bits FATAL, KEEP_BOM and WINDOWS_1252.
		#mode = 0;
		// The state of the stream the last call left open with stream: true, 0
		// at the start of one.
		#state = 0;

		constructor(label = undefined, options = undefined) {
			const what = "Failed to construct 'TextDecoder'";
			const l = label === undefined ? 'utf-8' : toStr(label);
			if (isDictionary(options, what)) {
				if (options.fatal) {
					this.#mode |= FATAL;
				}
				if (options.ignoreBOM) {
					this.#mode |= KEEP_BOM;
				}
			}
			const encoding = encodingOf(l);
			if (encoding < 0) {
				throw new RangeError(what + ": The encoding label provided ('" + (l.length > 40 ? apply(slice, l, [0, 40]) + '...' : l) + "') names neither UTF-8 nor windows-1252, the only encodings supported.");
			}
			this.#mode |= encoding;
		}

		get encoding() {
			return (this.#mode & WINDOWS_1252) !== 0 ? 'windows-1252' : 'utf-8';
		}

		get fatal() {
			return (this.#mode & FATAL) !== 0;
		}

		get ignoreBOM() {
			return (this.#mode & KEEP_BOM) !== 0;
		}

		decode(input = undefined, options = undefined) {
			const what = "Failed to execute 'decode' on 'TextDecoder'";
			const mode = this.#mode;
			// The arguments are converted first, and the bytes are those there
			// are after it: reading stream may run code that detaches the buffer.
			let buffer, name, isArray = false;
			if (input !== undefined) {
				if (isObject(input) && isView(input)) {
					name = apply(viewName, input, noArgs);
					isArray = name !== undefined;
					buffer = apply(isArray ? arrayBuffer : viewBuffer, input, noArgs);
				} else {
					buffer = input;
				}
				checkFixed(buffer, what);
			}
			const last = !(isDictionary(options, what) && options.stream);
			let offset = 0, length = 0;
			if (isArray) {
				offset = apply(arrayOffset, input, noArgs);
				length = apply(arrayLength, input, noArgs);
			} else if (buffer !== undefined) {
				length = lengthOf(buffer);
				if (buffer !== input && length !== 0) {
					offset = apply(viewOffset, input, noArgs);
					length = apply(viewLength, input, noArgs);
				}
			}

			let state = this.#state, out = '';
			// A stream that ends with no more bytes may still hold some of a
			// character.
			for (let i = 0; i < length || (i === 0 && last && state !== 0 && state !== STARTED);) {
				let b = '', n = 1;
				if (length > 0) {
					n = length - i > PIECE ? PIECE : length - i;
					b = apply(toBase64, n === length && name === 'Uint8Array' ? input : new Uint8Array(buffer, offset + i, n), noArgs);
				}
				i += n;
				const r = rawDecode(b, state, last && i >= length ? mode | LAST : mode);
				if (typeof r === 'string') {
					out += r;
					state = STARTED;
				} else if (typeof r === 'number') {
					this.#state = 0;
					throw new TypeError(what + ': The encoded data was not valid for encoding utf-8.');
				} else {
					out += r[0];
					state = r[1];
				}
			}
			this.#state = last ? 0 : state;
			return out;
		}
	}

	// shape gives the members of a class the attributes WebIDL gives them, as
	// that of url.js does.
	function shape(C, tag) {
		const proto = C.prototype;
		const keys = ownKeys(proto);
		for (let i = 0; i < keys.length; i++) {
			if (keys[i] !== 'constructor') {
				defineProperty(proto, keys[i], {__proto__: null, enumerable: true});
			}
		}
		defineProperty(proto, toStringTag, {__proto__: null, value: tag, writable: false, enumerable: false, configurable: true});
	}

	shape(TextEncoder, 'TextEncoder');
	shape(TextDecoder, 'TextDecoder');

	return setPrototypeOf([TextEncoder, TextDecoder], null);
})
