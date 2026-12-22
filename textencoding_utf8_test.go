// Copyright (c) 2026 The liustack/beastjs Authors.
// SPDX-License-Identifier: MIT
// Use of this source code is governed by the MIT license in LICENSE at the
// root of this repository.

package beastjs

import (
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"unicode/utf16"
)

// refDecoder is a TextDecoder of UTF-8 written step by step after the Encoding
// standard, a byte at a time, for the tests to hold the real one to:
// https://encoding.spec.whatwg.org/#utf-8-decoder and #dom-textdecoder-decode.
type refDecoder struct {
	fatal, ignoreBOM bool

	doNotFlush           bool
	bomSeen              bool
	codePoint            rune
	bytesSeen, bytesNeed int
	lower, upper         byte
}

func (d *refDecoder) reset() {
	d.codePoint, d.bytesSeen, d.bytesNeed, d.lower, d.upper = 0, 0, 0, 0x80, 0xBF
}

// decode is decode(b, {stream}), and ok false where it throws.
func (d *refDecoder) decode(b []byte, stream bool) (s string, ok bool) {
	if !d.doNotFlush {
		d.reset()
		d.bomSeen = false
	}
	d.doNotFlush = stream
	var out []rune
	fail := func() bool {
		if d.fatal {
			d.doNotFlush = false
			return true
		}
		out = append(out, 0xFFFD)
		return false
	}
	for i := 0; i < len(b); i++ {
		c := b[i]
		if d.bytesNeed == 0 {
			switch {
			case c <= 0x7F:
				out = append(out, rune(c))
			case c >= 0xC2 && c <= 0xDF:
				d.bytesNeed, d.codePoint = 1, rune(c&0x1F)
			case c >= 0xE0 && c <= 0xEF:
				if c == 0xE0 {
					d.lower = 0xA0
				}
				if c == 0xED {
					d.upper = 0x9F
				}
				d.bytesNeed, d.codePoint = 2, rune(c&0xF)
			case c >= 0xF0 && c <= 0xF4:
				if c == 0xF0 {
					d.lower = 0x90
				}
				if c == 0xF4 {
					d.upper = 0x8F
				}
				d.bytesNeed, d.codePoint = 3, rune(c&0x7)
			default:
				if fail() {
					return "", false
				}
			}
			continue
		}
		if c < d.lower || c > d.upper {
			d.reset()
			i-- // the byte is read again
			if fail() {
				return "", false
			}
			continue
		}
		d.lower, d.upper = 0x80, 0xBF
		d.codePoint = d.codePoint<<6 | rune(c&0x3F)
		if d.bytesSeen++; d.bytesSeen == d.bytesNeed {
			out = append(out, d.codePoint)
			d.reset()
		}
	}
	if !stream && d.bytesNeed != 0 {
		d.reset()
		if fail() {
			return "", false
		}
	}
	if len(out) > 0 && !d.ignoreBOM && !d.bomSeen {
		d.bomSeen = true
		if out[0] == 0xFEFF {
			out = out[1:]
		}
	}
	return string(out), true
}

// refEncode is the UTF-8 of as many whole characters of u as fit in room
// bytes, made one at a time, with U+FFFD for each lone surrogate, and how many
// units they are.
func refEncode(u []uint16, room int) (out []byte, read int) {
	for i := 0; i < len(u); {
		r, w := rune(u[i]), 1
		if r >= 0xD800 && r <= 0xDFFF {
			r = 0xFFFD
			if i+1 < len(u) {
				if p := utf16.DecodeRune(rune(u[i]), rune(u[i+1])); p != 0xFFFD {
					r, w = p, 2
				}
			}
		}
		var c []byte
		switch {
		case r < 0x80:
			c = []byte{byte(r)}
		case r < 0x800:
			c = []byte{0xC0 | byte(r>>6), 0x80 | byte(r&0x3F)}
		case r < 0x10000:
			c = []byte{0xE0 | byte(r>>12), 0x80 | byte(r>>6&0x3F), 0x80 | byte(r&0x3F)}
		default:
			c = []byte{0xF0 | byte(r>>18), 0x80 | byte(r>>12&0x3F), 0x80 | byte(r>>6&0x3F), 0x80 | byte(r&0x3F)}
		}
		if len(out)+len(c) > room {
			break
		}
		out = append(out, c...)
		i += w
		read = i
	}
	return out, read
}

// checkDecodeUTF8 compares decodeUTF8 of b, as the end of a stream and not,
// with refDecoder.
func checkDecodeUTF8(t *testing.T, b []byte) {
	t.Helper()
	for _, last := range []bool{true, false} {
		ref := refDecoder{ignoreBOM: true}
		want, _ := ref.decode(b, !last)
		strict := refDecoder{ignoreBOM: true, fatal: true}
		_, wantValid := strict.decode(b, !last)
		wantRest := 0
		if ref.bytesNeed > 0 {
			wantRest = 1 + ref.bytesSeen
		}
		out := make([]uint16, len(b))
		n, rest, valid := decodeUTF8(out, b, last)
		if got := string(utf16.Decode(out[:n])); got != want || rest != wantRest || valid != wantValid {
			t.Fatalf("% x, last %v: %q, %d bytes left, valid %v, want %q, %d, %v", b, last, got, rest, valid, want, wantRest, wantValid)
		}
	}
}

// TestTextDecodeUTF8 compares the decoder in Go with refDecoder on every
// sequence of up to two bytes, and of up to five of the bytes at the ends of
// the ranges of the standard, alone and behind eight ASCII bytes.
func TestTextDecodeUTF8(t *testing.T) {
	for i := range 256 {
		checkDecodeUTF8(t, []byte{byte(i)})
		for j := range 256 {
			checkDecodeUTF8(t, []byte{byte(i), byte(j)})
		}
	}
	edges := []byte{0x41, 0x80, 0x8F, 0x90, 0x9F, 0xA0, 0xBF, 0xC1, 0xC2, 0xE0, 0xE1, 0xED, 0xF0, 0xF1, 0xF4, 0xF5}
	b := []byte("abcdefgh")
	for i := range 1 << 20 {
		b = b[:8]
		for k := range 5 {
			b = append(b, edges[i>>(4*k)&15])
		}
		if i < 1<<16 {
			checkDecodeUTF8(t, b[:12])
		}
		if i%7 == 0 {
			checkDecodeUTF8(t, b[8:])
		}
	}
}

// textTokens are what the random texts are made of.
var textTokens = []string{
	"a", "hello, world ", "<div class=\"x\">", "é", "ß", "߿", "ࠀ", "水", "\ufeff", "\uffff", "𝄞", "\U0010ffff",
	"\xef\xbb\xbf", "\xef\xbb", "\xbf", "\x80", "\xc0", "\xc1\xbf", "\xc2", "\xe0\x80", "\xe0\xa0", "\xed\xa0\x80", "\xed\x9f\xbf",
	"\xf0\x9f\x92", "\xf0\x80", "\xf0\x90\x80", "\xf4\x90\x80\x80", "\xf5", "\xff", "\x00",
}

func randomBytes(r *rand.Rand, n int) []byte {
	var b []byte
	// Some texts are mostly well-formed, so that long runs are too.
	bad := r.IntN(3) == 0
	for len(b) < n {
		k := r.IntN(len(textTokens))
		if !bad && k > 11 && r.IntN(200) != 0 {
			k %= 12
		}
		b = append(b, strings.Repeat(textTokens[k], 1+r.IntN(4)*r.IntN(8))...)
	}
	return b
}

// textRandomJS makes a Uint8Array without the engine's base64, decodes the
// chunks of a string of bytes that end at cuts, and answers what each call
// gave, null where it threw.
const textRandomJS = `
	function bytesOf(s) {
		const b = new Uint8Array(s.length);
		for (let i = 0; i < s.length; i++) b[i] = s.charCodeAt(i);
		return b;
	}
	function charsOf(b) {
		let s = '';
		for (let i = 0; i < b.length; i++) s += String.fromCharCode(b[i]);
		return s;
	}
	function chunks(s, cuts, fatal, ignoreBOM) {
		const b = bytesOf(s), d = new TextDecoder('utf-8', {fatal, ignoreBOM}), out = [];
		let from = 0;
		for (const c of JSON.parse(cuts)) {
			const kind = from % 3;
			const part = kind === 0 ? b.subarray(from, c) : kind === 1 ? new DataView(b.buffer, from, c - from) : b.slice(from, c).buffer;
			from = c;
			try { out.push(d.decode(part, {stream: c < b.length})); } catch (e) { out.push(e instanceof TypeError ? null : String(e)); }
		}
		return JSON.stringify(out);
	}
	'ok'`

func latin1Of(t testing.TB, vm *VM, b []byte) Value {
	t.Helper()
	v, err := vm.NewStringLatin1(b)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

// callText calls the function name of the global object of vm.
func callText(t testing.TB, vm *VM, name string, args ...any) any {
	t.Helper()
	f, err := vm.EvalValue(bg, name)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Free()
	v, err := f.Call(bg, Value{}, args...)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

// TestTextDecodeRandom decodes random bytes in random chunks, most short and
// some longer than a piece, with each option, and compares what each call of
// decode gave with refDecoder.
func TestTextDecodeRandom(t *testing.T) {
	vm := newURLVM(t)
	urlEvalString(t, vm, textRandomJS)
	const seed = 20261223
	r := rand.New(rand.NewPCG(seed, 1))
	for i := range 3000 {
		n := r.IntN(40)
		if i%100 == 0 {
			n = textPiece + r.IntN(2*textPiece)
		}
		b := randomBytes(r, n)
		cuts := []int{}
		for at := 0; at < len(b); {
			step := r.IntN(8)
			if n >= textPiece {
				step = r.IntN(2 * textPiece)
				if r.IntN(2) == 0 {
					step = textPiece - 4 + r.IntN(8)
				}
			}
			at = min(at+step, len(b))
			cuts = append(cuts, at)
		}
		if len(cuts) > 0 && r.IntN(4) == 0 {
			// An end with no bytes of its own.
			cuts[len(cuts)-1] = max(0, len(b)-1)
			if len(cuts) > 1 && cuts[len(cuts)-2] > cuts[len(cuts)-1] {
				cuts = cuts[:len(cuts)-1]
			}
			b = b[:cuts[len(cuts)-1]]
			cuts = append(cuts, len(b))
		}
		ref := refDecoder{fatal: r.IntN(3) == 0, ignoreBOM: r.IntN(2) == 0}
		want := []*string{}
		from := 0
		for _, c := range cuts {
			if s, ok := ref.decode(b[from:c], c < len(b)); ok {
				want = append(want, &s)
			} else {
				want = append(want, nil)
			}
			from = c
		}
		in := latin1Of(t, vm, b)
		cutsJSON, _ := json.Marshal(cuts)
		fatal, ignoreBOM := ref.fatal, ref.ignoreBOM
		var got []*string
		if err := json.Unmarshal([]byte(callText(t, vm, "chunks", in, string(cutsJSON), fatal, ignoreBOM).(string)), &got); err != nil {
			t.Fatal(err)
		}
		in.Free()
		same := slices.EqualFunc(got, want, func(a, b *string) bool { return a == b || a != nil && b != nil && *a == *b })
		if !same {
			show := func(l []*string) string {
				s := ""
				for _, p := range l {
					if p == nil {
						s += " error"
					} else {
						s += fmt.Sprintf(" %.200q", *p)
					}
				}
				return s
			}
			t.Fatalf("seed %d, case %d, fatal %v, ignoreBOM %v, %.200x cut at %v: got%s, want%s", seed, i, fatal, ignoreBOM, b, cuts, show(got), show(want))
		}
	}
}

func randomUnits(r *rand.Rand, n int) []uint16 {
	u := make([]uint16, 0, n+16)
	kind := r.IntN(4)
	for len(u) < n {
		run := 1 + r.IntN(4)*r.IntN(12)
		var c uint16
		switch k := r.IntN(8); {
		case kind == 0 || k < 3:
			c = uint16(r.IntN(0x80))
		case kind == 1 || k == 3:
			c = uint16(r.IntN(0x100))
		case k == 4:
			c = uint16(r.IntN(0x900))
		case k == 5:
			c = uint16(0x4E00 + r.IntN(0x5000))
		case k == 6:
			c = uint16(0xD800 + r.IntN(0x800))
		default:
			for range run {
				u = utf16.AppendRune(u, rune(0x10000+r.IntN(0x100000)))
			}
			continue
		}
		for range run {
			u = append(u, c)
		}
	}
	return u
}

// TestTextEncodeRandom compares encode and encodeInto of random strings, some
// longer than a piece, with refEncode: the bytes, how many units were read,
// and that nothing else of the buffer changed.
func TestTextEncodeRandom(t *testing.T) {
	vm := newURLVM(t)
	urlEvalString(t, vm, textRandomJS+`;
		function encode(s) { return charsOf(new TextEncoder().encode(s)); }
		function encodeInto(s, room) {
			const all = new Uint8Array(room + 9).fill(0xAA);
			const r = new TextEncoder().encodeInto(s, all.subarray(4, 4 + room));
			for (let i = 0; i < all.length; i++) {
				if ((i < 4 || i >= 4 + r.written) && all[i] !== 0xAA) return 'byte ' + i + ' changed';
			}
			return r.read + ' ' + charsOf(all.subarray(4, 4 + r.written));
		}
		'ok'`)
	const seed = 20261223
	r := rand.New(rand.NewPCG(seed, 2))
	runes := func(b []byte) string {
		s := make([]rune, len(b))
		for i, c := range b {
			s[i] = rune(c)
		}
		return string(s)
	}
	for i := range 3000 {
		n := r.IntN(40)
		if i%100 == 0 {
			n = textPiece/3 + r.IntN(2*textPiece)
		}
		u := randomUnits(r, n)
		s, err := vm.NewStringUTF16(u)
		if err != nil {
			t.Fatal(err)
		}
		want, _ := refEncode(u, 4*len(u)+4)
		if got := callText(t, vm, "encode", s).(string); got != runes(want) {
			t.Fatalf("seed %d, case %d: encode of %.60x is not its UTF-8", seed, i, u)
		}
		room := r.IntN(len(want) + 4)
		want, read := refEncode(u, room)
		if got := callText(t, vm, "encodeInto", s, room).(string); got != fmt.Sprint(read)+" "+runes(want) {
			t.Fatalf("seed %d, case %d: encodeInto of %.60x with room for %d read %.20q, want %d", seed, i, u, room, got, read)
		}
		s.Free()
	}
}
