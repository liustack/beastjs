// Copyright (c) 2026 The liustack/beastjs Authors.
// SPDX-License-Identifier: MIT
// Use of this source code is governed by the MIT license in LICENSE at the
// root of this repository.

package intl // import "github.com/liustack/beastjs/intl"

import (
	"sync"
	"unicode"
	"unicode/utf8"
	"unsafe"

	"github.com/liustack/beastjs"
	gointl "github.com/liustack/beastjs/internal/gointl"
	"github.com/liustack/beastjs/internal/hostmem"
	"github.com/liustack/beastjs/internal/intlhook"
	"github.com/liustack/beastjs/internal/vmhook"
)

// toLocaleUpperCase and toLocaleLowerCase map case as ICU does for the
// languages V8 hands it: Turkish and Azeri, Lithuanian and, upper case
// only, Greek. Every other language maps as the engine's toUpperCase and
// toLowerCase do, which are Unicode's default full mappings. So Go maps only
// what the language's rules change, before the engine maps the rest: a
// Turkish "i" to "İ", which the engine then leaves as it is.

// caseLanguage is the language whose case rules apply to tag, the first of
// the locales as V8 reads them: "tr" for Turkish and Azeri, "lt", "el", or
// "" for the default rules. A tag that is not one is a RangeError.
func caseLanguage(tag string) (string, error) {
	c, err := goCanonicalizer()
	if err != nil {
		return "", err
	}

	l, err := c.Canonicalize(tag)
	if err != nil {
		return "", rangeError("Incorrect locale information provided")
	}

	switch lang := l.Language.String(); lang {
	case "tr", "az":
		return "tr", nil
	case "lt", "el":
		return lang, nil
	}
	return "", nil
}

// codePoint is the code point of s, a string as the engine holds it in
// WTF-8, at byte i, a lone surrogate as itself, and its length in bytes.
func codePoint(s string, i int) (rune, int) {
	switch c := s[i]; {
	case c < utf8.RuneSelf:
		return rune(c), 1
	case c >= 0xc2 && c <= 0xdf && i+1 < len(s) && s[i+1]&0xc0 == 0x80:
		// Two bytes, as utf8.DecodeRuneInString reads them, which does it
		// out of line: Greek and Cyrillic letters and the combining marks.
		return rune(c&0x1f)<<6 | rune(s[i+1]&0x3f), 2
	case c == 0xed && i+2 < len(s) && s[i+1] >= 0xa0:
		return rune(c&0x0f)<<12 | rune(s[i+1]&0x3f)<<6 | rune(s[i+2]&0x3f), 3
	}
	return utf8.DecodeRuneInString(s[i:])
}

// codePointBefore is the code point of s that ends at byte j, as codePoint
// reads it, and the byte it starts at. A byte that no code point read from
// before it ends at is one, as codePoint reads it: the engine's WTF-8 has
// none.
func codePointBefore(s string, j int) (rune, int) {
	i := j - 1
	for i > 0 && j-i < utf8.UTFMax && s[i]&0xc0 == 0x80 {
		i--
	}
	if c, n := codePoint(s, i); i+n == j {
		return c, i
	}
	c, _ := codePoint(s, j-1)
	return c, j - 1
}

func isSurrogate(c rune) bool { return c >= 0xd800 && c <= 0xdfff }

// A walk counts the steps of the passes of one call over a long text, the
// scans back and forth for a condition of the case rules included, and
// checks the call every intlhook.Piece steps, so that no pass runs whole
// with no check: toLocaleUpperCase('el') of 8 Mi units took 0.9 s on an
// Apple M4 with none. It also counts what Go takes for the call, before
// each allocation that grows with the text, and ends the call with the out
// of memory error when the VM has no room for it (TestCaseRoomCoversGo).
type walk struct {
	vm    *beastjs.VM
	steps int
	held  int64
	// gives gives back the output arrays of the call (bytes, units).
	gives []func()
	// room is the room of the VM, -1 for no limit, or unknownRoom before it
	// is asked: what Go takes does not change it, so it is asked once, when
	// the call first holds more than the door's fixed room, which the door
	// checked when it read the first argument.
	room int64
}

// unknownRoom is the room of a walk that has not asked the VM yet.
const unknownRoom = -2

// newWalk is the walk of a call on vm.
func newWalk(vm *beastjs.VM) *walk { return &walk{vm: vm, room: unknownRoom} }

// read tells w that the string was read, which may have joined it in the
// VM and taken some of the room: the room is asked again.
func (w *walk) read() { w.room = unknownRoom }

func (w *walk) step() {
	if w.steps++; w.steps == intlhook.Piece {
		w.check()
	}
}

// check is step's check of the call, apart so that step inlines.
//
//go:noinline
func (w *walk) check() {
	w.steps = 0
	intlhook.Check(w.vm)
}

// take counts n bytes more that Go takes for the call.
func (w *walk) take(n int64) {
	if w.held += n; w.held > intlhook.RoomFixed {
		w.over()
	}
}

// over checks the room for what the call holds past the door's fixed room.
//
//go:noinline
func (w *walk) over() {
	if w.room == unknownRoom {
		w.room = vmhook.Room(w.vm)
	}
	if w.room >= 0 && w.held > w.room {
		intlhook.Room(w.vm, w.held)
	}
}

// bytes is an empty array with room for n bytes: from 1 MiB a block
// (intlhook.Take), which done gives back. Go clears an allocation in one go,
// with no check of the call, while the OS hands over its pages; the pages of
// a block come as the rule writes them, a step at a time.
func (w *walk) bytes(n int) []byte {
	if !hostmem.Mapped[byte](n) {
		return make([]byte, 0, n)
	}
	b, give := intlhook.Take[byte](w.vm, n)
	w.gives = append(w.gives, give)
	return b[:0]
}

// units is bytes for an array of n UTF-16 code units.
func (w *walk) units(n int) []uint16 {
	if !hostmem.Mapped[uint16](n) {
		return make([]uint16, 0, n)
	}
	u, give := intlhook.Take[uint16](w.vm, n)
	w.gives = append(w.gives, give)
	return u[:0]
}

// done gives back the arrays of the walk: nothing may use them after.
func (w *walk) done() {
	for _, give := range w.gives {
		give()
	}
	w.gives = nil
}

// A caseOut takes the code points of what a case rule makes of a text, the
// unchanged ones included. A rule runs twice over the text: the first time
// caseOut counts the output, and whether the rule changed anything, and the
// second it writes the output into one array of that length, of bytes, or
// of UTF-16 code units when a lone surrogate is in it, which a Go string
// cannot carry to the engine. So the call holds its text once and its
// output once, and nothing more that grows with them.
type caseOut struct {
	// changed is whether the rule changed a code point, or dropped one.
	changed bool
	// lone is whether a lone surrogate is in the output.
	lone bool
	// size and wide are the length of the output in bytes of UTF-8 and in
	// UTF-16 code units.
	size, wide int
	// write is whether the output is written, into b, or into u when lone.
	write bool
	b     []byte
	u     []uint16
}

// put adds c to the output.
func (o *caseOut) put(c rune) {
	switch {
	case !o.write:
		switch {
		case isSurrogate(c):
			o.lone = true
			o.wide++
		case c > 0xffff:
			o.size += utf8.RuneLen(c)
			o.wide += 2
		default:
			o.size += utf8.RuneLen(c)
			o.wide++
		}
	case o.lone && c > 0xffff:
		c -= 0x10000
		o.u = append(o.u, uint16(0xd800+c>>10), uint16(0xdc00+c&0x3ff))
	case o.lone:
		o.u = append(o.u, uint16(c))
	default:
		o.b = utf8.AppendRune(o.b, c)
	}
}

// A caseRule puts what the case rules of a language make of s into o.
type caseRule func(w *walk, s string, o *caseOut) error

// premapCase maps in s, as WTF-8, what the case rules of lang, from
// caseLanguage, change, for the engine to map the rest: ok is false when
// they change nothing. The result is a string, or its UTF-16 code units when
// it has a lone surrogate, which a Go string cannot carry to the engine.
// Both live until the walk is done, after the engine has its own copy.
func premapCase(w *walk, s string, lang string, upper bool) (text string, wide []uint16, ok bool, err error) {
	var rule caseRule
	switch {
	case lang == "tr" && upper:
		rule = turkishUpper
	case lang == "tr":
		rule = turkishLower
	case lang == "lt" && upper:
		rule = lithuanianUpper
	case lang == "lt":
		rule = lithuanianLower
	case lang == "el" && upper:
		rule = greekUpper
	default:
		return "", nil, false, nil
	}

	var o caseOut
	if err := rule(w, s, &o); err != nil || !o.changed {
		return "", nil, false, err
	}
	// The output in one array, counted first.
	if o.lone {
		w.take(2 * int64(o.wide))
		o.u = w.units(o.wide)
	} else {
		w.take(int64(o.size))
		o.b = w.bytes(o.size)
	}
	size, units := o.size, o.wide
	o = caseOut{write: true, lone: o.lone, b: o.b, u: o.u}
	if err := rule(w, s, &o); err != nil {
		return "", nil, false, err
	}
	if o.lone {
		if len(o.u) != units {
			panic("intl: the case rule wrote another output than it counted")
		}
		return "", o.u, true, nil
	}
	if len(o.b) != size {
		panic("intl: the case rule wrote another output than it counted")
	}
	return unsafe.String(unsafe.SliceData(o.b), len(o.b)), nil, true, nil
}

var caseNormalizer = sync.OnceValues(gointl.NewNormalizer)

// dotType is ICU's dot type of c, which the conditions of SpecialCasing.txt
// look at: soft dotted, as "i", a combining mark above, of combining class
// 230, another combining mark, or none of those.
type dotType int

const (
	noDot dotType = iota
	softDotted
	above
	otherAccent
)

func dotTypeOf(n *gointl.Normalizer, c rune) dotType {
	if unicode.Is(unicode.Soft_Dotted, c) {
		return softDotted
	}
	switch n.CombiningClass(c) {
	case 0:
		return noDot
	case 230:
		return above
	}
	return otherAccent
}

// caseProps are dotTypeOf, isCased and isCaseIgnorable of the code points
// below 0x400 and from 0x1f00 to 0x1fff, read once from the tables, whose
// searches took longer than the rest of a step: the case rules ask them of
// nearly every code point of a text, in each of their two passes.
type caseProps struct {
	n     *gointl.Normalizer
	props [0x500]uint8
}

// The bits of a code point in caseProps.props.
const (
	propDot       = 3 // its dotType
	propCased     = 4
	propIgnorable = 8
)

var caseProperties = sync.OnceValues(func() (*caseProps, error) {
	n, err := caseNormalizer()
	if err != nil {
		return nil, err
	}

	p := &caseProps{n: n}
	for i := range p.props {
		c := rune(i)
		if c >= 0x400 {
			c += 0x1f00 - 0x400
		}
		v := uint8(dotTypeOf(n, c))
		if isCased(c) {
			v |= propCased
		}
		if isCaseIgnorable(c) {
			v |= propIgnorable
		}
		p.props[i] = v
	}
	return p, nil
})

// of is the bits of c, or false when the table does not have it.
func (p *caseProps) of(c rune) (uint8, bool) {
	switch {
	case c < 0x400:
		return p.props[c], true
	case c >= 0x1f00 && c < 0x2000:
		return p.props[c-0x1f00+0x400], true
	}
	return 0, false
}

func (p *caseProps) dot(c rune) dotType {
	if v, ok := p.of(c); ok {
		return dotType(v & propDot)
	}
	return dotTypeOf(p.n, c)
}

func (p *caseProps) cased(c rune) bool {
	if v, ok := p.of(c); ok {
		return v&propCased != 0
	}
	return isCased(c)
}

func (p *caseProps) ignorable(c rune) bool {
	if v, ok := p.of(c); ok {
		return v&propIgnorable != 0
	}
	return isCaseIgnorable(c)
}

// turkishUpper maps "i" to "İ".
func turkishUpper(w *walk, s string, o *caseOut) error {
	for i := 0; i < len(s); {
		w.step()
		c, n := codePoint(s, i)
		i += n
		if c == 'i' {
			c = 'İ'
			o.changed = true
		}
		o.put(c)
	}
	return nil
}

// turkishLower maps "İ" to "i" and an "I" that no dot above follows to "ı",
// and drops the dot above after an "I".
func turkishLower(w *walk, s string, o *caseOut) error {
	p, err := caseProperties()
	if err != nil {
		return err
	}

	for i := 0; i < len(s); {
		w.step()
		c, size := codePoint(s, i)
		m, drop := c, false
		switch c {
		case 'İ':
			m = 'i'
		case 'I':
			if !followedByDotAbove(w, p, s[i+size:]) {
				m = 'ı'
			}
		case 0x307:
			drop = precededByI(w, p, s[:i])
		}
		i += size
		if m != c || drop {
			o.changed = true
		}
		if !drop {
			o.put(m)
		}
	}
	return nil
}

// followedByDotAbove is SpecialCasing.txt's Before_Dot for what follows a
// character.
func followedByDotAbove(w *walk, p *caseProps, after string) bool {
	for i := 0; i < len(after); {
		w.step()
		c, size := codePoint(after, i)
		i += size
		if c == 0x307 {
			return true
		}
		if p.dot(c) != otherAccent {
			return false
		}
	}
	return false
}

// precededByI is SpecialCasing.txt's After_I for what precedes a character.
func precededByI(w *walk, p *caseProps, before string) bool {
	for j := len(before); j > 0; {
		w.step()
		c, i := codePointBefore(before, j)
		j = i
		if c == 'I' {
			return true
		}
		if p.dot(c) != otherAccent {
			return false
		}
	}
	return false
}

// lithuanianUpper drops a dot above after a soft dotted letter, which the
// upper case letter has no dot for.
func lithuanianUpper(w *walk, s string, o *caseOut) error {
	p, err := caseProperties()
	if err != nil {
		return err
	}

	for i := 0; i < len(s); {
		w.step()
		c, size := codePoint(s, i)
		drop := c == 0x307 && precededBySoftDotted(w, p, s[:i])
		i += size
		if drop {
			o.changed = true
			continue
		}
		o.put(c)
	}
	return nil
}

// precededBySoftDotted is SpecialCasing.txt's After_Soft_Dotted.
func precededBySoftDotted(w *walk, p *caseProps, before string) bool {
	for j := len(before); j > 0; {
		w.step()
		c, i := codePointBefore(before, j)
		j = i
		switch p.dot(c) {
		case softDotted:
			return true
		case otherAccent:
		default:
			return false
		}
	}
	return false
}

// lithuanianLower keeps the dot of "i" and "j" with an accent above: "I",
// "J" and "Į" with one following, and "Ì", "Í" and "Ĩ", which have one,
// map with a dot above.
func lithuanianLower(w *walk, s string, o *caseOut) error {
	p, err := caseProperties()
	if err != nil {
		return err
	}

	for i := 0; i < len(s); {
		w.step()
		c, size := codePoint(s, i)
		var mb [3]rune
		var m []rune
		switch c {
		case 'I', 'J', 'Į':
			if followedByMoreAbove(w, p, s[i+size:]) {
				m = append(mb[:0], unicode.ToLower(c), 0x307)
			}
		case 'Ì':
			m = append(mb[:0], 'i', 0x307, 0x300)
		case 'Í':
			m = append(mb[:0], 'i', 0x307, 0x301)
		case 'Ĩ':
			m = append(mb[:0], 'i', 0x307, 0x303)
		}
		i += size
		if m == nil {
			o.put(c)
			continue
		}
		o.changed = true
		for _, r := range m {
			o.put(r)
		}
	}
	return nil
}

// followedByMoreAbove is SpecialCasing.txt's More_Above.
func followedByMoreAbove(w *walk, p *caseProps, after string) bool {
	for i := 0; i < len(after); {
		w.step()
		c, size := codePoint(after, i)
		i += size
		switch p.dot(c) {
		case above:
			return true
		case otherAccent:
		default:
			return false
		}
	}
	return false
}

// The Greek upper case of ICU (ucasemap.cpp's GreekUpper): a letter is its
// capital without accents or breathings, but for the disjunctive "ή", a
// dialytika stays, and is added to an iota or upsilon after a vowel that
// lost its accent, as "άι" is "ΑΪ", and an iota subscript is a capital iota.
// A letter's data is its capital and these flags.
const (
	greekVowel              = 0x1000
	greekYpogegrammeni      = 0x2000
	greekAccent             = 0x4000
	greekDialytika          = 0x8000
	greekCombiningDialytika = 0x10000
	greekOtherDiacritic     = 0x20000
	greekUpperMask          = 0x3ff
	greekEitherDialytika    = greekDialytika | greekCombiningDialytika

	// The states between letters.
	greekAfterCased                      = 1
	greekAfterVowelWithPrecomposedAccent = 2
	greekAfterVowelWithCombiningAccent   = 4
	greekAfterVowelWithAccent            = greekAfterVowelWithPrecomposedAccent | greekAfterVowelWithCombiningAccent
	greekVowelAccentAndDialytka          = greekVowel | greekAccent | greekDialytika
)

// greekLetters are the data of the Greek letters and their spellings with
// diacritics, worked out from their decompositions as ICU's tables are, and
// the caseProps that greekUpper asks too.
var greekLetters = sync.OnceValues(func() (*greekTable, error) {
	p, err := caseProperties()
	if err != nil {
		return nil, err
	}

	n, m := p.n, &greekTable{props: p}
	add := func(c rune) {
		d := []rune(n.Normalize(string(c), gointl.NFD))
		base := d[0]
		if !unicode.Is(unicode.Greek, base) || !unicode.IsLetter(base) {
			return
		}

		up := unicode.ToUpper(base)
		if up == base && !unicode.IsUpper(base) || up > greekUpperMask {
			return
		}

		data := uint32(up)
		switch up {
		case 'Α', 'Ε', 'Η', 'Ι', 'Ο', 'Υ', 'Ω':
			data |= greekVowel
		}
		for _, mark := range d[1:] {
			f := greekDiacritic(mark)
			if f == greekCombiningDialytika {
				// Spelled with the letter, which a combining one after it
				// is told apart from.
				f = greekDialytika
			}
			data |= f
		}
		m.set(c, data)
	}
	for c := rune(0x370); c <= 0x3ff; c++ {
		add(c)
	}
	for c := rune(0x1f00); c <= 0x1fff; c++ {
		add(c)
	}
	add(0x2126)
	return m, nil
})

// A greekTable is the data of each Greek letter, 0 for any other code point,
// in arrays, which a map took four times as long to read.
type greekTable struct {
	props *caseProps
	greek [0x90]uint32
	// extended is the data of the Greek Extended block, from 0x1f00.
	extended [0x100]uint32
	ohm      uint32
}

func (g *greekTable) set(c rune, data uint32) {
	switch {
	case c >= 0x370 && c < 0x400:
		g.greek[c-0x370] = data
	case c >= 0x1f00 && c < 0x2000:
		g.extended[c-0x1f00] = data
	case c == 0x2126:
		g.ohm = data
	default:
		panic("intl: a Greek letter out of the Greek blocks")
	}
}

func (g *greekTable) data(c rune) uint32 {
	switch {
	case c >= 0x370 && c < 0x400:
		return g.greek[c-0x370]
	case c >= 0x1f00 && c < 0x2000:
		return g.extended[c-0x1f00]
	case c == 0x2126:
		return g.ohm
	}
	return 0
}

// greekDiacritic is the flag of a combining diacritic after a Greek letter,
// or 0 for any other character.
func greekDiacritic(c rune) uint32 {
	switch c {
	case 0x300, 0x301, 0x342, 0x302, 0x303, 0x311:
		return greekAccent
	case 0x308:
		return greekCombiningDialytika
	case 0x344:
		return greekCombiningDialytika | greekAccent
	case 0x345:
		return greekYpogegrammeni
	case 0x304, 0x306, 0x313, 0x314, 0x343:
		return greekOtherDiacritic
	}
	return 0
}

// isCased and isCaseIgnorable are Unicode's Cased and Case_Ignorable, as
// ICU's ucase_getTypeOrIgnorable has them, from Go's tables.
func isCased(c rune) bool {
	return unicode.IsUpper(c) || unicode.IsLower(c) || unicode.IsTitle(c) ||
		unicode.Is(unicode.Other_Lowercase, c) || unicode.Is(unicode.Other_Uppercase, c)
}

func isCaseIgnorable(c rune) bool {
	switch c {
	// Word_Break MidLetter, MidNumLet and Single_Quote.
	case 0x27, 0x2e, 0x3a, 0xb7, 0x387, 0x55f, 0x5f4, 0x2018, 0x2019, 0x2024, 0x2027, 0xfe13, 0xfe52, 0xfe55,
		0xff07, 0xff0e, 0xff1a:
		return true
	}
	return unicode.In(c, unicode.Mn, unicode.Me, unicode.Cf, unicode.Lm, unicode.Sk)
}

// followedByCased reports whether a cased letter follows, past case
// ignorable characters.
func followedByCased(w *walk, p *caseProps, after string) bool {
	for i := 0; i < len(after); {
		w.step()
		c, size := codePoint(after, i)
		i += size
		switch {
		case p.ignorable(c):
		case p.cased(c):
			return true
		default:
			return false
		}
	}
	return false
}

// greekUpper maps the Greek letters of s, and the diacritics after them, to
// their capitals. A Greek letter counts as a change, even one that is its
// own capital.
func greekUpper(w *walk, s string, o *caseOut) error {
	letters, err := greekLetters()
	if err != nil {
		return err
	}

	state := 0
	for i := 0; i < len(s); {
		w.step()
		c, size := codePoint(s, i)
		next := i + size
		nextState := 0
		switch {
		case letters.props.ignorable(c):
			nextState |= state & greekAfterCased
		case letters.props.cased(c):
			nextState |= greekAfterCased
		}
		data := letters.data(c)
		if data == 0 {
			o.put(c)
			i, state = next, nextState
			continue
		}

		o.changed = true
		up := rune(data & greekUpperMask)
		if data&greekVowel != 0 && state&greekAfterVowelWithAccent != 0 && (up == 'Ι' || up == 'Υ') {
			// Spelled as the accent was: "άι" is "ΑΪ".
			if state&greekAfterVowelWithPrecomposedAccent != 0 {
				data |= greekDialytika
			} else {
				data |= greekCombiningDialytika
			}
		}
		ypogegrammeni := 0
		if data&greekYpogegrammeni != 0 {
			ypogegrammeni = 1
		}
		precomposedAccent := data&greekAccent != 0
		for next < len(s) {
			w.step()
			mark, size := codePoint(s, next)
			f := greekDiacritic(mark)
			if f == 0 {
				break
			}

			data |= f
			if f&greekYpogegrammeni != 0 {
				ypogegrammeni++
			}
			next += size
		}
		if data&greekVowelAccentAndDialytka == greekVowel|greekAccent {
			if precomposedAccent {
				nextState |= greekAfterVowelWithPrecomposedAccent
			} else {
				nextState |= greekAfterVowelWithCombiningAccent
			}
		}
		addTonos := false
		switch {
		case up == 'Η' && data&greekAccent != 0 && ypogegrammeni == 0 && state&greekAfterCased == 0 &&
			!followedByCased(w, letters.props, s[next:]):
			// The disjunctive "ή", "or", keeps its accent.
			if precomposedAccent {
				up = 'Ή'
			} else {
				addTonos = true
			}
		case data&greekDialytika != 0 && up == 'Ι':
			up, data = 'Ϊ', data&^greekEitherDialytika
		case data&greekDialytika != 0 && up == 'Υ':
			up, data = 'Ϋ', data&^greekEitherDialytika
		}
		o.put(up)
		if data&greekEitherDialytika != 0 {
			o.put(0x308)
		}
		if addTonos {
			o.put(0x301)
		}
		for ; ypogegrammeni > 0; ypogegrammeni-- {
			o.put('Ι')
		}
		i, state = next, nextState
	}
	return nil
}
