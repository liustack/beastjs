// Copyright (c) 2026 The liustack/beastjs Authors.
// SPDX-License-Identifier: MIT
// Use of this source code is governed by the MIT license in LICENSE at the
// root of this repository.

package beastjs

import (
	"encoding/base64"
	"encoding/binary"
	"errors"
	"sync"
	"unicode/utf8"
	"unsafe"
)

// The Builtins textencoding.js is called with. Each takes and answers at most
// textPiece bytes of UTF-8, in base64 (textencoding.go says why), and keeps
// nothing between two calls: the state of a stream is a number textencoding.js
// keeps and hands back. Each answers undefined when the call is to end: the
// uncatchable error is then pending and the answer is not read.

// textPiece is the most bytes of UTF-8 of one call, PIECE of textencoding.js.
// It is a multiple of 3, so the base64 of a whole piece has no padding. A
// call with a piece takes about 0.1 ms on an Apple M4.
const textPiece = 48 << 10

// A textScratch is the memory a call works in: the bytes of a piece, with the
// up to 3 that the piece before left, and the units they decode to, never more
// than the bytes. textShort is for a short piece, on the stack.
type textScratch struct {
	b [textPiece + 3]byte
	u [textPiece + 3]uint16
}

type textShort struct {
	b [256]byte
	u [256]uint16
}

// textScratches keeps the textScratch of calls that ended, about 144 KiB
// each, for the next, as utf16Scratch does.
var textScratches = sync.Pool{New: func() any { return new(textScratch) }}

// The bits of the last argument of decodeText, as textencoding.js numbers
// them: throw at bytes that are not UTF-8, keep a byte order mark, no more
// bytes come, and the bytes are windows-1252.
const (
	textFatal = 1 << iota
	textKeepBOM
	textLast
	textWindows1252
)

// The state of a stream between two calls of decodeText: its low 24 bits are
// the bytes of a character that is not whole yet, the first lowest, then come
// how many they are, and textStarted once the stream gave a character.
const (
	textHeldShift = 24
	textStarted   = 1 << 26
)

// errTextArgs is the error for arguments textencoding.js does not hand its
// Builtins, which no script can call.
var errTextArgs = errors.New("beastjs: internal error: the arguments of a function of TextEncoder or TextDecoder")

// textArg returns the characters of argument i, a string, as Args.chars does.
// It ends the Builtin when a rope cannot be joined, and is false for another
// value.
func textArg(a Args, i int) (latin1 []byte, wide []uint16, release func(), ok bool) {
	latin1, wide, release, ok = a.chars(i)
	if !ok && failed(a, i) {
		panic(stopped{})
	}
	return latin1, wide, release, ok
}

// textInt returns argument i when it is a whole number from 0 up.
func textInt(a Args, i int) (int, bool) {
	f, ok := a.Number(i)
	n := int(f)
	return n, ok && n >= 0 && float64(n) == f
}

// encodeTextBuiltin is encode(s): the UTF-8 of s in base64 when it is one
// piece, else how many bytes it is.
var encodeTextBuiltin = newBuiltin("encode", 1, func(a Args) (Value, error) {
	latin1, wide, release, ok := textArg(a, 0)
	if !ok {
		return Value{}, errTextArgs
	}
	defer release()
	vm := a.VM()
	n := len(latin1) + len(wide)
	if n <= textPiece {
		v, read, _, err := encodePiece(vm, latin1, wide, textPiece)
		if err != nil || read == n {
			return v, err
		}
		v.Free()
	}
	size := 0
	for lo := 0; lo < n; {
		if lo > 0 {
			checkStop(vm)
		}
		hi := min(lo+pieceUnits, n)
		if wide == nil {
			size += hi - lo + latin1Extra(latin1[lo:hi])
		} else {
			hi = lo + pairEnd(wide[lo:], hi-lo)
			size += utf16Len(wide[lo:hi])
		}
		lo = hi
	}
	return vm.NewInt(size), nil
})

// encodeTextIntoBuiltin is encodeInto(s, start, room): the UTF-8 in base64 of
// as many whole characters of s from the unit start as fit in room bytes and
// in a piece, how many units they are and how many bytes, in an array.
var encodeTextIntoBuiltin = newBuiltin("encodeInto", 3, func(a Args) (Value, error) {
	latin1, wide, release, ok := textArg(a, 0)
	if !ok {
		return Value{}, errTextArgs
	}
	defer release()
	start, ok := textInt(a, 1)
	room, ok2 := textInt(a, 2)
	if !ok || !ok2 || start > len(latin1)+len(wide) {
		return Value{}, errTextArgs
	}
	if wide != nil {
		wide = wide[start:]
	} else {
		latin1 = latin1[start:]
	}
	vm := a.VM()
	v, read, written, err := encodePiece(vm, latin1, wide, min(room, textPiece))
	if err != nil {
		return Value{}, err
	}
	defer v.Free()
	return vm.NewArray(v, vm.NewInt(read), vm.NewInt(written))
})

// encodePiece returns the UTF-8 in base64 of as many whole characters as fit
// in room bytes, at most textPiece, of the start of a string: latin1, or wide
// when it is not nil. read is how many units they are and written how many
// bytes.
func encodePiece(vm *VM, latin1 []byte, wide []uint16, room int) (v Value, read, written int, err error) {
	if wide == nil {
		// ASCII is its UTF-8, where the engine holds it.
		n := min(len(latin1), room)
		if asciiLen(latin1[:n]) == n {
			v, err = base64String(vm, latin1[:n])
			return v, n, n, err
		}
	}
	var short textShort
	b := short.b[:]
	if room = min(room, 3*(len(latin1)+len(wide))); room > len(b) {
		s := textScratches.Get().(*textScratch)
		defer textScratches.Put(s)
		b = s.b[:]
	}
	if wide == nil {
		read, written = encodeLatin1(b[:room], latin1)
	} else {
		read, written = encodeUTF16(b[:room], wide)
	}
	v, err = base64String(vm, b[:written])
	return v, read, written, err
}

// base64String returns the javascript string of the base64 of b, written where
// the engine holds it.
func base64String(vm *VM, b []byte) (Value, error) {
	n := base64.StdEncoding.EncodedLen(len(b))
	v, p := vm.newStringChars(n, false)
	if isException(v) {
		return Value{}, vm.errFromException()
	}
	if p != 0 {
		base64.StdEncoding.Encode(unsafe.Slice((*byte)(addr(p)), n), b)
	}
	return Value{vm: vm, v: v}, nil
}

// encodeLatin1 writes to out the UTF-8 of as many characters of b, each a code
// point below U+0100, as fit whole, and returns how many it read and wrote.
func encodeLatin1(out, b []byte) (read, written int) {
	for read < len(b) {
		if c := b[read]; c >= utf8.RuneSelf {
			if len(out)-written < 2 {
				break
			}
			out[written], out[written+1] = 0xC0|c>>6, 0x80|c&0x3F
			read++
			written += 2
			continue
		}
		n := asciiLen(b[read:min(len(b), read+len(out)-written)])
		if n == 0 {
			break
		}
		copy(out[written:], b[read:read+n])
		read += n
		written += n
	}
	return read, written
}

// encodeUTF16 writes to out the UTF-8 of as many characters of u as fit whole,
// a lone surrogate as U+FFFD, and returns how many units it read and how many
// bytes it wrote.
func encodeUTF16(out []byte, u []uint16) (read, written int) {
	for read < len(u) {
		// What fits whatever the characters are, which utf16Write takes at once:
		// a unit is at most 3 bytes.
		n := min(len(u)-read, (len(out)-written)/3)
		if n > 0 && n < len(u)-read && isPair(u[read+n-1:]) {
			n--
		}
		if n == 0 {
			// The last few bytes: one character, if it fits.
			n = 1
			if isPair(u[read:]) {
				n = 2
			}
			if utf16Len(u[read:read+n]) > len(out)-written {
				break
			}
			var b [6]byte
			written += copy(out[written:], b[:utf16Write(b[:], u[read:read+n], false)])
			read += n
			continue
		}
		written += utf16Write(out[written:], u[read:read+n], false)
		read += n
	}
	return read, written
}

// isPair reports whether u starts with a surrogate pair.
func isPair(u []uint16) bool {
	return len(u) > 1 && u[0]&0xFC00 == 0xD800 && u[1]&0xFC00 == 0xDC00
}

// pairEnd is n, or n + 1 when a surrogate pair of u would be cut at n, which
// is from 1 to len(u).
func pairEnd(u []uint16, n int) int {
	if isPair(u[n-1:]) {
		n++
	}
	return n
}

// decodeTextBuiltin is decode(b64, state, mode): the text of the bytes in
// base64 b64, at most textPiece, which follow what state says of the stream,
// with the bits of mode. It answers the string when the state after it is
// textStarted alone, an array of the string and the state for another, and 0
// for bytes that are not UTF-8 with textFatal. With textWindows1252 the bytes
// are windows-1252, each one a character, and the answer is the string.
var decodeTextBuiltin = newBuiltin("decode", 3, func(a Args) (Value, error) {
	enc, _, release, ok := textArg(a, 0)
	if !ok {
		return Value{}, errTextArgs
	}
	defer release()
	state, ok := textInt(a, 1)
	mode, ok2 := textInt(a, 2)
	held := state >> textHeldShift & 3
	if !ok || !ok2 || base64.StdEncoding.DecodedLen(len(enc)) > textPiece {
		return Value{}, errTextArgs
	}

	var short textShort
	b, u := short.b[:], short.u[:]
	if held+base64.StdEncoding.DecodedLen(len(enc)) > len(b) {
		s := textScratches.Get().(*textScratch)
		defer textScratches.Put(s)
		b, u = s.b[:], s.u[:]
	}
	for i := range held {
		b[i] = byte(state >> (8 * i))
	}
	n, err := base64.StdEncoding.Decode(b[held:], enc)
	if err != nil {
		return Value{}, errTextArgs
	}
	b = b[:held+n]
	vm := a.VM()
	if asciiLen(b) == len(b) && len(b) > 0 {
		return vm.NewStringLatin1(b)
	}

	if mode&textWindows1252 != 0 {
		if !decodeWindows1252(u, b) {
			return vm.NewStringLatin1(b)
		}
		return vm.NewStringUTF16(u[:len(b)])
	}

	units, rest, valid := decodeUTF8(u, b, mode&textLast != 0)
	if !valid && mode&textFatal != 0 {
		return vm.NewInt(0), nil
	}
	u = u[:units]
	after := state & textStarted
	if units > 0 {
		if after == 0 && mode&textKeepBOM == 0 && u[0] == 0xFEFF {
			u = u[1:]
		}
		after = textStarted
	}
	v, err := vm.NewStringUTF16(u)
	if err != nil || after == textStarted && rest == 0 {
		return v, err
	}
	defer v.Free()
	for i, c := range b[len(b)-rest:] {
		after |= int(c) << (8 * i)
	}
	after |= rest << textHeldShift
	return vm.NewArray(v, vm.NewInt(after))
})

// windows1252High are the characters of the bytes 0x80 to 0x9F in windows-1252,
// as the index of the Encoding standard has them
// (https://encoding.spec.whatwg.org/index-windows-1252.txt): the 5 bytes the
// code page leaves out are the control of their number. Every other byte is
// the character of its number.
var windows1252High = [32]uint16{
	0x20AC, 0x0081, 0x201A, 0x0192, 0x201E, 0x2026, 0x2020, 0x2021,
	0x02C6, 0x2030, 0x0160, 0x2039, 0x0152, 0x008D, 0x017D, 0x008F,
	0x0090, 0x2018, 0x2019, 0x201C, 0x201D, 0x2022, 0x2013, 0x2014,
	0x02DC, 0x2122, 0x0161, 0x203A, 0x0153, 0x009D, 0x017E, 0x0178,
}

// decodeWindows1252 reports whether a byte of b is one of windows1252High,
// and when one is it writes to out, which has room for a unit a byte of b,
// the UTF-16 of the windows-1252 b. Without one, b is its own text in 8-bit
// units.
func decodeWindows1252(out []uint16, b []byte) bool {
	i := 0
	for ; i < len(b); i++ {
		if b[i]-0x80 < 0x20 {
			break
		}
	}
	if i == len(b) {
		return false
	}
	out = out[:len(b)]
	for j, c := range b[:i] {
		out[j] = uint16(c)
	}
	for ; i < len(b); i++ {
		c := b[i]
		if c-0x80 < 0x20 {
			out[i] = windows1252High[c-0x80]
		} else {
			out[i] = uint16(c)
		}
	}
	return true
}

// decodeUTF8 writes to out, which has room for a unit a byte of b, the UTF-16
// of the UTF-8 b, as the decoder of the Encoding standard gives it: the longest
// start of a character that something else follows is one U+FFFD, and so is
// each byte that starts none. It returns how many units it wrote, how many
// bytes at the end of b start a character that is not whole, which it leaves
// unless last is set, and whether all of b was UTF-8.
func decodeUTF8(out []uint16, b []byte, last bool) (units, rest int, valid bool) {
	out = out[:len(b)]
	valid = true
	j := 0
	for i := 0; i < len(b); {
		c := b[i]
		if c < utf8.RuneSelf {
			// Eight ASCII bytes at a time.
			for i+8 <= len(b) {
				w := binary.LittleEndian.Uint64(b[i:])
				if w&0x8080808080808080 != 0 {
					break
				}
				o := (*[8]uint16)(out[j:])
				for k := range o {
					o[k] = uint16(byte(w >> (8 * k)))
				}
				i += 8
				j += 8
			}
			for i < len(b) && b[i] < utf8.RuneSelf {
				out[j] = uint16(b[i])
				i++
				j++
			}
			continue
		}
		// need is how many bytes follow c, and lo and hi bound the first of
		// them: no character is written longer than it has to be, is a
		// surrogate or is past U+10FFFF.
		need, lo, hi := 0, byte(0x80), byte(0xBF)
		r := uint32(0)
		switch {
		case c >= 0xC2 && c <= 0xDF:
			need, r = 1, uint32(c&0x1F)
		case c >= 0xE0 && c <= 0xEF:
			need, r = 2, uint32(c&0x0F)
			if c == 0xE0 {
				lo = 0xA0
			} else if c == 0xED {
				hi = 0x9F
			}
		case c >= 0xF0 && c <= 0xF4:
			need, r = 3, uint32(c&0x07)
			if c == 0xF0 {
				lo = 0x90
			} else if c == 0xF4 {
				hi = 0x8F
			}
		}
		k := 1
		for ; k <= need && i+k < len(b); k++ {
			x := b[i+k]
			if x < lo || x > hi {
				break
			}
			lo, hi = 0x80, 0xBF
			r = r<<6 | uint32(x&0x3F)
		}
		switch {
		case need > 0 && k > need:
			if r >= 0x10000 {
				r -= 0x10000
				out[j] = uint16(0xD800 + r>>10)
				j++
				r = 0xDC00 + r&0x3FF
			}
			out[j] = uint16(r)
		case need > 0 && i+k == len(b) && !last:
			return j, k, valid
		default:
			valid = false
			out[j] = utf8.RuneError
		}
		i += k
		j++
	}
	return j, 0, valid
}

// textBridge is the list of Builtins textencoding.js is a function of, in its
// order.
var textBridge = []*Builtin{encodeTextBuiltin, encodeTextIntoBuiltin, decodeTextBuiltin}
