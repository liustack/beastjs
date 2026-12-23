// Copyright (c) 2026 The liustack/beastjs Authors.
// SPDX-License-Identifier: MIT
// Use of this source code is governed by the MIT license in LICENSE at the
// root of this repository.

package beastjs

import (
	"fmt"
	"strconv"
	"strings"
	"sync"
	"testing"
)

// textWorks is what a script that uses both classes answers once they are
// made.
const (
	textWorks     = `new TextDecoder().decode(new TextEncoder().encode('é水𝄞')) + new TextEncoder().encode('é水𝄞').length`
	textWorksGave = "é水𝄞9"
)

// textCases runs each script of cases on a VM of its own, after setup, and
// compares the string it gives.
func textCases(t *testing.T, setup string, cases [][2]string) {
	t.Helper()
	for _, c := range cases {
		vm := newURLVM(t)
		if setup != "" {
			urlEvalString(t, vm, setup)
		}
		if got := urlEvalString(t, vm, "String("+jsEval(c[0])+")"); got != c[1] {
			t.Errorf("%s: got %q, want %q", c[0], got, c[1])
		}
	}
}

// textErrorJS defines caught(f): the name of what f throws, or what it gives.
const textErrorJS = `
	var caught = (f) => { try { return 'no error: ' + f(); } catch (e) { return e.name; } };
	var U = (...a) => Uint8Array.of(...a);
	'ok'`

// TestTextShape checks what the classes and their prototypes are made of
// against what WebIDL gives them, as a browser has them.
func TestTextShape(t *testing.T) {
	got := urlEvalString(t, newURLVM(t), `(function () {
		var out = [];
		function name(k) { return typeof k === 'symbol' ? 'Symbol(' + k.description + ')' : k; }
		function dump(label, o) {
			Reflect.ownKeys(o).forEach(function (k) {
				var d = Object.getOwnPropertyDescriptor(o, k), s = label + '.' + name(k);
				var bits = (d.writable ? 'W' : '-') + (d.enumerable ? 'E' : '-') + (d.configurable ? 'C' : '-');
				if (!('value' in d)) s += ' ' + bits + ' ' + d.get.name + ' ' + d.get.length + (d.set ? ' set' : '');
				else if (typeof d.value === 'function') s += ' ' + bits + ' function ' + d.value.name + ' ' + d.value.length;
				else s += ' ' + bits + ' ' + (typeof d.value === 'object' ? 'object' : d.value);
				out.push(s);
			});
		}
		[['TextEncoder', TextEncoder], ['TextDecoder', TextDecoder]].forEach(function (c) {
			var d = Object.getOwnPropertyDescriptor(globalThis, c[0]);
			out.push(c[0] + ' ' + (d.writable ? 'W' : '-') + (d.enumerable ? 'E' : '-') + (d.configurable ? 'C' : '-'));
			dump(c[0], c[1]);
			dump(c[0] + '.prototype', c[1].prototype);
			var o = new c[1]();
			out.push(Object.prototype.toString.call(o) + ' ' + Reflect.ownKeys(o).length + ' ' +
				(Object.getPrototypeOf(c[1]) === Function.prototype) + (Object.getPrototypeOf(c[1].prototype) === Object.prototype) +
				(c[1].prototype.constructor === c[1]));
		});
		out.push(String(TextDecoder.prototype.decode));
		return out.join('\n');
	})()`)
	if got != textShape {
		t.Errorf("got\n%s\nwant\n%s", got, textShape)
	}
}

const textShape = `TextEncoder W-C
TextEncoder.length --C 0
TextEncoder.name --C TextEncoder
TextEncoder.prototype --- object
TextEncoder.prototype.constructor W-C function TextEncoder 0
TextEncoder.prototype.encoding -EC get encoding 0
TextEncoder.prototype.encode WEC function encode 0
TextEncoder.prototype.encodeInto WEC function encodeInto 2
TextEncoder.prototype.Symbol(Symbol.toStringTag) --C TextEncoder
[object TextEncoder] 0 truetruetrue
TextDecoder W-C
TextDecoder.length --C 0
TextDecoder.name --C TextDecoder
TextDecoder.prototype --- object
TextDecoder.prototype.constructor W-C function TextDecoder 0
TextDecoder.prototype.encoding -EC get encoding 0
TextDecoder.prototype.fatal -EC get fatal 0
TextDecoder.prototype.ignoreBOM -EC get ignoreBOM 0
TextDecoder.prototype.decode WEC function decode 0
TextDecoder.prototype.Symbol(Symbol.toStringTag) --C TextDecoder
[object TextDecoder] 0 truetruetrue
function decode() {
    [native code]
}`

// TestTextDecodeEnds has the cases of UTF-8 of the tests of web-platform-tests
// that go on with another encoding (testdata/encoding/known-failures.txt).
func TestTextDecodeEnds(t *testing.T) {
	textCases(t, textErrorJS+`;
		// each call: whether more bytes come, and the bytes
		var calls = (...l) => { const d = new TextDecoder(); return l.map(([more, ...b]) => escape(d.decode(U(...b), {stream: more}))).join(); };
		'ok'`, [][2]string{
		{`calls([false, 0xF0], [false, 0xF0, 0x9F], [false, 0xF0, 0x9F, 0x92])`, "%uFFFD,%uFFFD,%uFFFD"},
		{`calls([false, 0xF0, 0x9F, 0x41], [false, 0xF0, 0x41, 0x42], [false, 0xF0, 0x41, 0xF0], [false, 0xF0, 0x8F, 0x92])`, "%uFFFDA,%uFFFDAB,%uFFFDA%uFFFD,%uFFFD%uFFFD%uFFFD"},
		{`calls([true, 0xF0], [false], [false])`, ",%uFFFD,"},
		{`calls([true, 0xF0], [true, 0x9F], [false])`, ",,%uFFFD"},
		{`calls([true, 0xF0, 0x9F], [false, 0x92])`, ",%uFFFD"},
		{`calls([true, 0xF0, 0x9F], [true, 0x41], [false])`, ",%uFFFDA,"},
		{`calls([true, 0xF0, 0x41, 0xF0], [false])`, "%uFFFDA,%uFFFD"},
		{`calls([true, 0xF0], [true, 0x8F], [true, 0x92], [false])`, ",%uFFFD%uFFFD,%uFFFD,"},
		{`calls([true, 0xF0, 0xC2, 0x80, 0x2A], [false])`, "%uFFFD%80*,"},
		{`calls([true, 0xF0], [true, 0xC2], [true, 0x80], [true, 0x2A], [false])`, ",%uFFFD,%80,*,"},
		{`calls([true, 0xF0], [true, 0xC2, 0x80, 0x2A], [false])`, ",%uFFFD%80*,"},
		// A mark at the start of the stream goes, whole or in parts, and once.
		{`calls([true, 0xEF, 0xBB], [true, 0xBF], [true, 0xEF, 0xBB], [true, 0xBF], [false, 0x42], [false, 0xEF, 0xBB, 0xBF, 0x43])`, ",,,%uFEFF,B,C"},
		{`calls([true], [true, 0xEF], [true], [true, 0xBB, 0xBF, 0x41], [true, 0xEF, 0xBB, 0xBF], [false])`, ",,,A,%uFEFF,"},
		{`calls([false, 0xEF, 0xBB], [false, 0xBF])`, "%uFFFD,%uFFFD"},
		{`caught(() => new TextDecoder('utf-8', {fatal: true}).decode(U(0xC0)))`, "TypeError"},
		// An error starts the decoder anew, and what the call had is gone.
		{`var d = new TextDecoder('utf-8', {fatal: true}); caught(() => d.decode(U(0x41, 0xFF, 0x42, 0xE6), {stream: true})) + d.decode(U(0xEF, 0xBB, 0xBF, 0x43), {stream: true}) + d.decode()`, "TypeErrorC"},
		{`var d = new TextDecoder('utf-8', {fatal: true}); d.decode(U(0xE6), {stream: true}) + caught(() => d.decode()) + d.decode(U(0x43))`, "TypeErrorC"},
		// A call cut off by an error of its arguments leaves the stream as it was.
		{`var d = new TextDecoder(); d.decode(U(0xE6, 0xB0), {stream: true}); caught(() => d.decode(1)) + caught(() => d.decode(U(1), {get stream() { throw new RangeError() }})) + d.decode(U(0xB4))`, "TypeErrorRangeError水"},
	})
}

// TestTextLabels checks each label of the standard for UTF-8 with white space
// and in capitals, and that every other label is a RangeError, which names it.
func TestTextLabels(t *testing.T) {
	vm := newURLVM(t)
	if _, err := vm.Eval(bg, readFile(t, "testdata/encoding/wpt/resources/encodings.js")); err != nil {
		t.Fatal(err)
	}
	got := urlEvalString(t, vm, `(function () {
		let good = 0, refused = 0;
		for (const section of encodings_table) for (const encoding of section.encodings) for (const label of encoding.labels) {
			for (const l of [label, label.toUpperCase(), ' \t\n\f\r' + label + '\r\f\n\t ']) {
				try {
					const name = new TextDecoder(l).encoding;
					if (name !== encoding.name.toLowerCase() || name !== 'utf-8' && name !== 'windows-1252') return 'takes ' + l;
					good++;
				} catch (e) {
					if (!(e instanceof RangeError) || encoding.name === 'UTF-8' || encoding.name === 'windows-1252') return l + ': ' + e;
					refused++;
				}
			}
		}
		return good + ' ' + (refused > 550);
	})()`)
	// 6 labels of UTF-8 and 17 of windows-1252, each written three ways
	if got != "69 true" {
		t.Error(got)
	}
	textCases(t, textErrorJS, [][2]string{
		{`new TextDecoder(undefined).encoding + new TextDecoder('UTF8', null).fatal`, "utf-8false"},
		{`['', ' ', 'utf-8\0', '\vutf-8', '\u00a0utf-8', 'utf 8', 'utf-88', 'ＵＴＦ-8', null, {}].map((l) => caught(() => new TextDecoder(l))).join()`, strings.Repeat("RangeError,", 9) + "RangeError"},
		{`caught(() => new TextDecoder(Symbol()))`, "TypeError"},
		{`new TextDecoder(' '.repeat(1 << 20) + 'latin1' + ' '.repeat(1 << 20)).encoding`, "windows-1252"},
		{`caught(() => new TextDecoder(' '.repeat(1 << 20) + 'latin2' + ' '.repeat(1 << 20)))`, "RangeError"},
		{`['latin 1', 'latin-1', 'iso-8859-15', 'windows-1251', 'cp1250', 'ascii\0', 'l2', 'iso_8859-1:1988'].map((l) => caught(() => new TextDecoder(l))).join()`, strings.Repeat("RangeError,", 7) + "RangeError"},
		{`new TextDecoder(' '.repeat(1 << 16) + 'utf8').encoding`, "utf-8"},
		{`try { new TextDecoder('utf-16le') } catch (e) { e.message }`, "Failed to construct 'TextDecoder': The encoding label provided ('utf-16le') names neither UTF-8 nor windows-1252, the only encodings supported."},
		{`try { new TextDecoder('x'.repeat(1 << 20)) } catch (e) { e.message.length < 200 }`, "true"},
		{`new TextEncoder('latin1').encoding`, "utf-8"},
	})
}

// TestTextWindows1252 checks the one other encoding a TextDecoder takes,
// windows-1252, which the standard also gives the names ascii, latin1 and
// iso-8859-1: every byte is a character, the 32 from 0x80 those of the index of
// the standard (the 27 the code page defines as iconv gives them, and the 5 it
// leaves out as the control of their number), so fatal never throws, no byte
// order mark is taken away and a stream holds nothing between two calls.
func TestTextWindows1252(t *testing.T) {
	high := []rune{0x20AC, 0x81, 0x201A, 0x0192, 0x201E, 0x2026, 0x2020, 0x2021, 0x02C6, 0x2030, 0x0160, 0x2039, 0x0152, 0x8D, 0x017D, 0x8F,
		0x90, 0x2018, 0x2019, 0x201C, 0x201D, 0x2022, 0x2013, 0x2014, 0x02DC, 0x2122, 0x0161, 0x203A, 0x0153, 0x9D, 0x017E, 0x0178}
	var all strings.Builder
	for b := range 256 {
		c := rune(b)
		if b >= 0x80 && b < 0xA0 {
			c = high[b-0x80]
		}
		all.WriteString(strconv.Itoa(int(c)))
		if b < 255 {
			all.WriteByte(',')
		}
	}
	textCases(t, textErrorJS+"; var every = new Uint8Array(256).map((_, i) => i); var codes = (s) => Array.from(s, (c) => c.charCodeAt(0)).join(); var w = (o) => new TextDecoder('windows-1252', o)", [][2]string{
		{"codes(w().decode(every))", all.String()},
		{"codes(w({fatal: true}).decode(every))", all.String()},
		{"w().decode(every).length", "256"},
		{"var d = w({fatal: true, ignoreBOM: true}); d.encoding + ' ' + d.fatal + ' ' + d.ignoreBOM", "windows-1252 true true"},
		{"var d = new TextDecoder('ASCII'); d.encoding + ' ' + d.fatal + ' ' + d.ignoreBOM", "windows-1252 false false"},
		{"Object.prototype.toString.call(w())", "[object TextDecoder]"},
		// The three bytes of the byte order mark of UTF-8 are three characters,
		// with ignoreBOM or without, and so are the two of UTF-16.
		{"codes(w().decode(new Uint8Array([0xEF, 0xBB, 0xBF, 0x41])))", "239,187,191,65"},
		{"codes(w({ignoreBOM: true}).decode(new Uint8Array([0xEF, 0xBB, 0xBF, 0x41])))", "239,187,191,65"},
		{"codes(w().decode(new Uint8Array([0xFF, 0xFE, 0x41, 0])))", "255,254,65,0"},
		// Bytes that are not UTF-8 are characters, and nothing waits for more.
		{"codes(w({fatal: true}).decode(new Uint8Array([0xC3, 0x28, 0xF0, 0x9F, 0x80])))", "195,40,240,376,8364"},
		{"var d = w(); codes(d.decode(new Uint8Array([0xE2, 0x82]), {stream: true})) + ' ' + codes(d.decode(new Uint8Array([0xAC]), {stream: true})) + ' ' + codes(d.decode())", "226,8218 172 "},
		{"w().decode() + w().decode(new Uint8Array(0)) + w().decode(undefined, {stream: true})", ""},
		// Every kind of buffer, as for UTF-8.
		{"var b = new Uint8Array([0x63, 0x61, 0x66, 0xE9, 0x80]); [w().decode(b), w().decode(b.buffer), w().decode(new DataView(b.buffer, 1, 3)), w().decode(new Uint16Array(b.buffer, 0, 2)), w().decode(b.subarray(3))].join('|')", "café€|café€|afé|café|é€"},
		{"caught(() => w().decode(new ArrayBuffer(8, {maxByteLength: 16}))) + caught(() => w().decode('abc')) + caught(() => w().decode(1))", "TypeErrorTypeErrorTypeError"},
		// A text of more than one piece, with a byte from 0x80 at each end of a
		// piece and a run without any.
		{"var n = 200000, b = new Uint8Array(n).map((_, i) => i * 7 + (i >> 8)), s = w().decode(b), bad = -1; for (let i = 0; i < n && bad < 0; i++) if (s.charCodeAt(i) !== w().decode(b.subarray(i, i + 1)).charCodeAt(0)) bad = i; s.length + ' ' + bad", "200000 -1"},
		{"var b = new Uint8Array(150000).fill(0xE9); b[49151] = 0x80; b[49152] = 0x99; b[98303] = 0x9F; var s = w().decode(b); [s.length, s.charCodeAt(49150), s.charCodeAt(49151), s.charCodeAt(49152), s.charCodeAt(98303), s.charCodeAt(98304), s.charCodeAt(149999)].join()", "150000,233,8364,8482,376,233,233"},
		{"var b = new Uint8Array(150000).fill(0x41); var s = w().decode(b); s.length + s.slice(0, 3) + s.slice(-2)", "150000AAAAA"},
		// The encoder is UTF-8 whatever it is given.
		{"new TextEncoder('windows-1252').encode('é€').join()", "195,169,226,130,172"},
	})
}

// TestTextArguments checks how the arguments are converted, in what order, and
// what each kind of buffer gives.
func TestTextArguments(t *testing.T) {
	textCases(t, textErrorJS, [][2]string{
		// Options are read in the order of their names, after the label.
		{`var o = ''; new TextDecoder({toString() { o += 'label '; return 'utf-8' }}, {get ignoreBOM() { o += 'ignoreBOM ' }, get fatal() { o += 'fatal ' }}); o`, "label fatal ignoreBOM "},
		{`caught(() => new TextDecoder('nope', {get fatal() { throw new SyntaxError() }}))`, "SyntaxError"},
		{`caught(() => new TextDecoder('utf-8', 1)) + caught(() => new TextDecoder('utf-8', 'x')) + new TextDecoder('utf-8', () => {}).fatal`, "TypeErrorTypeErrorfalse"},
		{`var d = new TextDecoder('utf-8', {fatal: 'x', ignoreBOM: 1}); d.fatal + ' ' + d.ignoreBOM`, "true true"},
		// encode
		{`var e = new TextEncoder(); [e.encode(), e.encode(undefined), e.encode(null), e.encode(12), e.encode([1, 2]), e.encode({})].map((b) => b.length).join()`, "0,0,4,2,3,15"},
		{`caught(() => new TextEncoder().encode(Symbol()))`, "TypeError"},
		{`var b = new TextEncoder().encode('abc'); [b.constructor === Uint8Array, b.byteOffset, b.buffer.byteLength, b.buffer.resizable, new TextEncoder().encode('').buffer.byteLength].join()`, "true,0,3,false,0"},
		{`var e = new TextEncoder(); e.encode('a') === e.encode('a')`, "false"},
		// encodeInto
		{`caught(() => new TextEncoder().encodeInto()) + caught(() => new TextEncoder().encodeInto('a'))`, "TypeErrorTypeError"},
		{`['x', null, undefined, {}, [1], new ArrayBuffer(1), new DataView(new ArrayBuffer(1)), new Int8Array(1), new Uint8ClampedArray(1), Object.create(Uint8Array.prototype), new Proxy(new Uint8Array(1), {})].map((d) => caught(() => new TextEncoder().encodeInto('', d))).join()`, strings.Repeat("TypeError,", 10) + "TypeError"},
		{`JSON.stringify(new TextEncoder().encodeInto('é𝄞x', new Uint8Array(6))) + Object.keys(new TextEncoder().encodeInto('', new Uint8Array(1)))`, `{"read":3,"written":6}read,written`},
		{`var b = new Uint8Array(4); JSON.stringify(new TextEncoder().encodeInto({toString() { b.buffer.transfer(); return 'ab' }}, b))`, `{"read":0,"written":0}`},
		{`class B extends Uint8Array {} var b = new B(4); JSON.stringify(new TextEncoder().encodeInto('abcdef', b)) + b`, `{"read":4,"written":4}97,98,99,100`},
		// decode of each kind of view and buffer
		{`var b = U(88, 0xE6, 0xB0, 0xB4, 0x61, 0x62, 0x63, 89).buffer, d = new TextDecoder(); [d.decode(b), d.decode(new DataView(b, 1, 3)), d.decode(new DataView(b, 4)), d.decode(new Uint8Array(b, 1, 4)), d.decode(new Uint16Array(b, 4, 1)), d.decode(new BigInt64Array(b)), d.decode(new Uint8ClampedArray(b, 7)), d.decode(new Float32Array(b, 4))].join()`, "X水abcY,水,abcY,水a,ab,X水abcY,Y,abcY"},
		{`var b = new SharedArrayBuffer(4); new Uint8Array(b).set([97, 98, 99, 100]); var d = new TextDecoder(); [d.decode(b), d.decode(new Uint8Array(b, 1)), d.decode(new DataView(b, 2, 1)), JSON.stringify(new TextEncoder().encodeInto('é', new Uint8Array(b, 2)))].join() + new Uint8Array(b)`, `abcd,bcd,c,{"read":1,"written":2}97,98,195,169`},
		{`[null, 1, 'x', {}, [97], {buffer: new ArrayBuffer(1)}, Object.create(ArrayBuffer.prototype), new Proxy(new ArrayBuffer(1), {})].map((v) => caught(() => new TextDecoder().decode(v))).join()`, strings.Repeat("TypeError,", 7) + "TypeError"},
		{`caught(() => new TextDecoder().decode(undefined, 1)) + new TextDecoder().decode(undefined, null) + new TextDecoder().decode()`, "TypeError"},
		// A detached buffer has no bytes.
		{`var b = new ArrayBuffer(4), v = [b, new Uint8Array(b), new DataView(b), new Uint16Array(b, 2)]; b.transfer(); v.map((x) => new TextDecoder().decode(x)).join() + JSON.stringify(new TextEncoder().encodeInto('a', v[1]))`, `,,,{"read":0,"written":0}`},
		{`var b = U(97, 98).buffer; new TextDecoder().decode(new DataView(b), {get stream() { b.transfer(); return true }})`, ""},
		// WebIDL refuses a buffer that can change its length, and a view of one.
		{`var r = new ArrayBuffer(4, {maxByteLength: 8}), g = new SharedArrayBuffer(4, {maxByteLength: 8}); [() => new TextDecoder().decode(r), () => new TextDecoder().decode(new Uint8Array(r)), () => new TextDecoder().decode(new DataView(r, 1, 1)), () => new TextDecoder().decode(g), () => new TextDecoder().decode(new Uint8Array(g)), () => new TextEncoder().encodeInto('', new Uint8Array(r)), () => new TextEncoder().encodeInto('', new Uint8Array(g))].map(caught).join()`, strings.Repeat("TypeError,", 6) + "TypeError"},
		// input is converted before options
		{`caught(() => new TextDecoder().decode(1, {get stream() { throw new RangeError() }}))`, "TypeError"},
		// The result does not change with the buffer after the call.
		{`var b = U(0xE6, 0xB0), d = new TextDecoder(); d.decode(b, {stream: true}); b.fill(0); d.decode(U(0xB4))`, "水"},
	})
}

// TestTextForged calls the members without new, on what is not a TextEncoder
// or a TextDecoder, and on subclasses.
func TestTextForged(t *testing.T) {
	textCases(t, textErrorJS, [][2]string{
		{`caught(() => TextEncoder()) + caught(() => TextDecoder('utf-8')) + caught(() => TextDecoder.call({}))`, "TypeErrorTypeErrorTypeError"},
		{`(function () {
			let n = 0;
			for (const C of [TextEncoder, TextDecoder]) {
				const own = new C(), other = C === TextEncoder ? new TextDecoder() : new TextEncoder();
				for (const o of [undefined, null, {}, 1, C, C.prototype, Object.create(C.prototype), Object.create(own), new Proxy(own, {}), other]) {
					for (const k of Object.keys(C.prototype)) {
						const d = Object.getOwnPropertyDescriptor(C.prototype, k);
						if (caught(() => (d.get || d.value).call(o, 'x', new Uint8Array(1))) !== 'TypeError') return C.name + '.' + k;
						n++;
					}
				}
			}
			return n;
		})()`, "70"},
		{`class E extends TextEncoder {} class D extends TextDecoder { constructor() { super('utf8', {fatal: true}) } decode(b) { return '<' + super.decode(b) + '>' } } new D().decode(new E().encode('é')) + new D().fatal + (new E() instanceof TextEncoder)`, "<é>truetrue"},
		{`function F() {} F.prototype = null; var o = Reflect.construct(TextDecoder, [], F); (Object.getPrototypeOf(o) === Object.prototype) + TextDecoder.prototype.decode.call(o, U(97))`, "truea"},
	})
}

// TestTextTampered checks that a page that changed the built-ins before it
// first touched the classes, or after, changes nothing they do, and that none
// of what it put there is called.
func TestTextTampered(t *testing.T) {
	const tamper = `(function () {
		// What this uses it takes first, and its loops use no iterator.
		const {defineProperty: define, getOwnPropertyDescriptor: describe, getPrototypeOf: proto} = Object, {ownKeys} = Reflect;
		const bad = (what) => function () { throw new Error('page ' + what); };
		const put = (o, k, name) => define(o, k, {__proto__: null, get: bad(name), set: bad(name), configurable: true});
		const spoil = (o) => {
			const keys = ownKeys(o), n = keys.length;
			for (let i = 0; i < n; i++) {
				const k = keys[i], d = describe(o, k), name = typeof k === 'symbol' ? 'a symbol' : k;
				if (!d.configurable) continue;
				if (d.get) put(o, k, name);
				else if (typeof d.value === 'function' && k !== 'constructor') define(o, k, {__proto__: null, value: bad(name), configurable: true, writable: true});
			}
		};
		const O = Object, TA = proto(Uint8Array), names = ['Uint8Array', 'ArrayBuffer', 'DataView', 'SharedArrayBuffer', 'String', 'TypeError', 'RangeError', 'Symbol', 'Reflect', 'Object', 'Array', 'Function'];
		const all = [TA, TA.prototype, Uint8Array.prototype, ArrayBuffer.prototype, SharedArrayBuffer.prototype, DataView.prototype, Uint8Array, ArrayBuffer, String.prototype, String,
			Array.prototype, proto([][Symbol.iterator]()), Function.prototype, Reflect, O];
		const keys = ['0', '1', '2', 'value', 'done', 'read', 'written', 'buffer', 'stream', 'get', 'set'];
		for (let i = 0; i < all.length; i++) spoil(all[i]);
		for (let i = 0; i < names.length; i++) globalThis[names[i]] = bad(names[i]);
		for (let i = 0; i < keys.length; i++) put(all[10], keys[i], 'Array.prototype.' + keys[i]);
		for (let i = 0; i < keys.length; i++) put(O.prototype, keys[i], 'Object.prototype.' + keys[i]);
		return 'ok';
	})()`
	// The battery touches no built-in the page changed: a big string goes in
	// and out in pieces, and a short one at once.
	const prepare = `
		var long = 'aé水𝄞'.repeat(20000), longer = long + '\0', into = new Uint8Array(200001), view = new DataView(new Uint8Array([97, 98]).buffer), shared = new SharedArrayBuffer(3);
		'ok'`
	const battery = `(function () {
		const e = new TextEncoder(), d = new TextDecoder(' UTF-8 ', {ignoreBOM: true, fatal: false});
		const b = e.encode(long), r = e.encodeInto(long, into);
		let refused = '';
		try { new TextDecoder('utf-16le'); } catch (x) { refused += x.name; }
		try { d.decode({}); } catch (x) { refused += x.name; }
		return (d.decode(b) === long) + ' ' + r.read + ' ' + r.written + ' ' + (d.decode(into) === longer) + ' ' + d.decode(view) + d.decode(shared).length +
			d.decode(e.encode('é')) + d.decode(b, {__proto__: null, stream: true}).length + ' ' + refused + ' ' + d.ignoreBOM + d.fatal;
	})()`
	const want = "true 100000 200000 true ab3é100000 RangeErrorTypeError truefalse"
	plain := newURLVM(t)
	urlEvalString(t, plain, prepare)
	if got := urlEvalString(t, plain, battery); got != want {
		t.Fatalf("a page that changes nothing: got %q, want %q", got, want)
	}
	for _, first := range []bool{true, false} {
		vm := newURLVM(t)
		urlEvalString(t, vm, prepare)
		if first {
			urlEvalString(t, vm, textWorks)
		}
		urlEvalString(t, vm, tamper)
		if got := urlEvalString(t, vm, battery); got != want {
			t.Errorf("touched before the change %v: got %q, want %q", first, got, want)
		}
	}
	// A let or a class of the page that takes the name of a built-in is not
	// what the classes use.
	vm := newURLVM(t)
	urlEvalString(t, vm, `let String = null, Object = null, Reflect = null, Uint8Array = null, ArrayBuffer = null, DataView = null, Symbol = null, TypeError = null, RangeError = null; class SharedArrayBuffer {} 'ok'`)
	if got := urlEvalString(t, vm, textWorks); got != textWorksGave {
		t.Errorf("with bindings of the page: %q", got)
	}
}

// countTextLoads returns the count of the loads of textencoding.js during the
// test.
func countTextLoads(t *testing.T) *int {
	t.Helper()
	n := new(int)
	textLoadHook = func() { *n++ }
	t.Cleanup(func() { textLoadHook = nil })
	return n
}

// TestTextIsLazy checks that NewVM and a page that touches neither name do not
// load textencoding.js, that the first touch of one makes both, once, and that
// a page can change the two names as any other global.
func TestTextIsLazy(t *testing.T) {
	loads := countTextLoads(t)
	vm := newURLVM(t)
	for _, js := range []string{
		`'ok'`,
		`String('TextEncoder' in globalThis) + Object.prototype.hasOwnProperty.call(globalThis, 'TextDecoder')`,
		`for (const k in globalThis) {} Object.getOwnPropertyNames(globalThis).filter(k => k.startsWith('Text')).join()`,
		`function f() { return typeof TextDecoder; } 'ok'`,
		`new URL('http://h/').href`,
	} {
		urlEvalString(t, vm, js)
		if *loads != 0 {
			t.Fatalf("%s loaded textencoding.js", js)
		}
	}
	if got := urlEvalString(t, vm, `f() + typeof TextEncoder + `+textWorks); got != "functionfunction"+textWorksGave || *loads != 1 {
		t.Fatalf("got %q after %d loads", got, *loads)
	}
	for _, c := range [][2]string{
		{`typeof TextEncoder`, "function"},
		{`globalThis.TextDecoder.name`, "TextDecoder"},
		{`JSON.stringify(Object.getOwnPropertyDescriptor(globalThis, 'TextEncoder'))`, `{"writable":true,"enumerable":false,"configurable":true}`},
		{`TextEncoder = 1; typeof TextEncoder + typeof TextDecoder`, "numberfunction"},
		{`delete globalThis.TextEncoder; typeof TextEncoder + typeof TextDecoder`, "undefinedfunction"},
		{`class TextEncoder {} new TextEncoder().encode === undefined`, "true"},
		{`Object.freeze(globalThis); new TextDecoder().encoding`, "utf-8"},
		// What a bundle with a polyfill does.
		{`globalThis.TextEncoder ??= 1; typeof TextEncoder`, "function"},
		{`globalThis.TextEncoder = class Mine {}; TextEncoder.name + new TextDecoder().decode(new Uint8Array([97]))`, "Minea"},
	} {
		*loads = 0
		vm := newURLVM(t)
		if got := urlEvalString(t, vm, "String("+jsEval(c[0])+")"); got != c[1] || *loads > 1 {
			t.Errorf("%s: got %q after %d loads, want %q", c[0], got, *loads, c[1])
		}
	}
}

// TestTextFirstUseFails runs out of memory, and is interrupted, at points of
// the first use of the classes. The use ends with the error, and the next one
// works.
func TestTextFirstUseFails(t *testing.T) {
	loads := countTextLoads(t)
	failed := 0
	for more := int64(0); ; more += 1 << 10 {
		*loads = 0
		vm := newURLVM(t)
		urlEvalString(t, vm, `JSON; ''`)
		vm.GC(bg, FullGC)
		vm.setMemoryLimit(vm.MemorySize() + more)
		v, err := vm.Eval(bg, textWorks)
		vm.setMemoryLimit(NoLimit)
		if err == nil {
			if v != textWorksGave {
				t.Fatalf("with %d bytes more: %v", more, v)
			}
			break
		}
		if *loads > 0 {
			failed++
		}
		if got := urlEvalString(t, vm, textWorks); got != textWorksGave {
			t.Fatalf("after a first use with %d bytes more failed: %q", more, got)
		}
		vm.Close()
		if more > 4<<20 {
			t.Fatal("the first use never works")
		}
	}
	if failed == 0 {
		t.Error("no first use ran out of memory in the load")
	}

	cut := 0
	for k := 0; k <= 10100; k += 101 { // a little over the engine's 10000 between checks
		*loads = 0
		vm := newURLVM(t)
		if err := vm.SetGlobal("interrupt", hostFunc(func([]any) (any, error) {
			vm.interrupt()
			return nil, nil
		})); err != nil {
			t.Fatal(err)
		}
		if _, err := vm.Eval(bg, fmt.Sprintf(`for (let i = 0; i < %d; i++) {}`, k)); err != nil {
			t.Fatal(err)
		}
		_, err := vm.Eval(bg, `interrupt(); `+textWorks+`; for (;;) {}`)
		urlWantUncatchable(t, err, true)
		first := *loads
		if got := urlEvalString(t, vm, textWorks); got != textWorksGave {
			t.Fatalf("interrupted %d instructions later, then: %q", k, got)
		}
		if first > 0 && *loads > first {
			cut++
		}
		vm.Close()
	}
	t.Logf("%d first uses ran out of memory in the load, %d were interrupted in it", failed, cut)
}

// TestTextManyVMs checks that VMs that used the classes, one after another and
// 16 at once, leave nothing in Go, and that the state of a decoder is that of
// its own VM.
func TestTextManyVMs(t *testing.T) {
	use := `(function () {
		const e = new TextEncoder(), d = new TextDecoder(), long = 'aé水𝄞'.repeat(12000 + n);
		d.decode(e.encode('水').subarray(0, 2), {stream: true});
		return (new TextDecoder().decode(e.encode(long)) === long) + d.decode(e.encode('水').subarray(2));
	})()`
	run := func(n int) error {
		vm, err := NewVM(nil)
		if err != nil {
			return err
		}
		defer vm.Close()
		got, err := vm.Eval(bg, fmt.Sprintf("var n = %d; %s", n, use))
		if err == nil && got != "true水" {
			err = fmt.Errorf("VM %d: %v", n, got)
		}
		return err
	}
	var before uint64
	const vms = 1000
	for i := range vms {
		if i == vms/10 {
			before = heapAfterGC()
		}
		if err := run(i); err != nil {
			t.Fatal(err)
		}
	}
	var wg sync.WaitGroup
	for g := range 16 {
		wg.Go(func() {
			for i := range 20 {
				if err := run(g*100 + i); err != nil {
					t.Error(err)
				}
			}
		})
	}
	wg.Wait()
	if after := heapAfterGC(); after > before+1<<20 {
		t.Errorf("the Go heap grew from %d to %d bytes over %d VMs", before, after, vms)
	}
}
