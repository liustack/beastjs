// Copyright (c) 2026 The liustack/beastjs Authors.
// SPDX-License-Identifier: MIT
// Use of this source code is governed by the MIT license in LICENSE at the
// root of this repository.

package beastjs // import "github.com/liustack/beastjs"

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// bytecodeFormats is every bytecode format of liustack/beastjs since the
// version byte left the numbers of upstream QuickJS, oldest first: its
// BC_VERSION (engine/quickjs.c), the hash bytecodeFormatHash gives for the
// engine of that format, the first release that has it, "" while no release
// does, and a note for a change the hash cannot see (see BC_VERSION). The
// last row is the format of the next release: until a release has it, a
// change of the format changes the hash of that row in place. Once a release
// has it (its release is set before the tag, see
// docs/internals/releasing.md), the next change of the format raises
// BC_VERSION and adds a row. A row of a release never changes.
var bytecodeFormats = []struct {
	version int
	hash    string
	release string
	note    string
}{
	{0x91, "5659d0a171cc8ac5b212aab586731c6eba184daea958f21d8277f2c444145fa9", "v0.36.0", ""},
}

// bytecodeFormatParts are the pieces of the engine that make the format of
// bytecode: the opcodes and their operands, the atoms the engine has from
// the start (the bytecode names them by number), the opcodes of a regexp and
// the layout of its bytecode and plan (a regexp literal is kept as its
// bytecode), and of quickjs.c the writer and the reader and the values they
// write: the kinds of closure variables, of variables and of functions, the
// coding of the line table, the modes of a function, the operand of
// OP_special_object and whether the short opcodes are made. A part is a whole
// file, the lines from the one that holds start to the next one that holds
// end, or every line that lines matches. The BC_VERSION line of the part with
// version is left out of the hash.
var bytecodeFormatParts = []struct {
	file, start, end string
	lines            *regexp.Regexp
	version          bool
}{
	{file: "quickjs-opcode.h"},
	{file: "quickjs-atom.h"},
	{file: "libregexp-opcode.h"},
	{file: "libregexp.h"},
	{file: "libregexp.c"},
	{file: "quickjs.c", start: "/* binary object writer & reader */", end: "/* runtime functions & objects */", version: true},
	{file: "quickjs.c", lines: regexp.MustCompile(`(?m)^#define (SHORT_OPCODES|JS_MODE_[A-Z_]+|PC2LINE_[A-Z_]+)\b.*$`)},
	{file: "quickjs.c", start: "    JS_CLOSURE_LOCAL,", end: "} JSClosureTypeEnum;"},
	{file: "quickjs.c", start: "    JS_VAR_NORMAL,", end: "} JSVarKindEnum;"},
	{file: "quickjs.c", start: "typedef enum JSFunctionKindEnum {", end: "} JSFunctionKindEnum;"},
	{file: "quickjs.c", start: "    OP_SPECIAL_OBJECT_ARGUMENTS,", end: "} OPSpecialObjectEnum;"},
	{file: "regvm-bodies.h", lines: regexp.MustCompile(`(?m)^#define OP_DEFINE_METHOD_[A-Z_]+\b.*$`)},
}

// bcVersionLine is the line of engine/quickjs.c that sets BC_VERSION: 0x80
// and the number of the format.
var bcVersionLine = regexp.MustCompile(`(?m)^#define BC_VERSION \(0x80 \| ([0-9]+)\)\r?\n`)

// bytecodeFormatHash returns the SHA-256 of the C of bytecodeFormatParts in
// engine/, comments and the line of BC_VERSION left out and every run of
// white space taken as one space, in hex, and the version BC_VERSION sets.
func bytecodeFormatHash(t *testing.T) (string, int) {
	return bytecodeFormatHashIn(t, "engine")
}

// bytecodeFormatHashIn is bytecodeFormatHash of the engine in dir.
func bytecodeFormatHashIn(t *testing.T, dir string) (string, int) {
	t.Helper()
	h := sha256.New()
	version := -1
	for _, p := range bytecodeFormatParts {
		src, err := os.ReadFile(filepath.Join(dir, p.file))
		if err != nil {
			t.Fatal(err)
		}
		switch {
		case p.lines != nil:
			m := p.lines.FindAll(src, -1)
			if m == nil {
				t.Fatalf("engine/%s: no line matches %s", p.file, p.lines)
			}
			src = bytes.Join(m, []byte("\n"))
		case p.start != "":
			i := bytes.Index(src, []byte(p.start))
			j := -1
			if i >= 0 {
				j = bytes.Index(src[i:], []byte(p.end))
			}
			if i < 0 || j < 0 {
				t.Fatalf("engine/%s: no %q, then %q", p.file, p.start, p.end)
			}
			line := bytes.LastIndexByte(src[:i], '\n') + 1
			src = src[line : i+j+len(p.end)]
		}
		if p.version {
			m := bcVersionLine.FindSubmatch(src)
			if m == nil {
				t.Fatalf("engine/%s: no line %q in the writer", p.file, "#define BC_VERSION (0x80 | N)")
			}
			n, err := strconv.Atoi(string(m[1]))
			if err != nil || n < 1 || n > 127 {
				t.Fatalf("engine/%s: BC_VERSION is 0x80 | %s, want 0x80 | 1 to 127", p.file, m[1])
			}
			version = 0x80 | n
			src = bcVersionLine.ReplaceAll(src, nil)
		}
		fmt.Fprintf(h, "%s\x00%s\x00", p.file, stripC(src))
	}
	return hex.EncodeToString(h.Sum(nil)), version
}

// stripC returns the C code src without its comments, with every run of
// white space as one space, so that a comment or a layout of the code does
// not count. It knows string and character literals, nothing else.
func stripC(src []byte) string {
	var b strings.Builder
	space := false
	put := func(c byte) {
		if space && b.Len() > 0 {
			b.WriteByte(' ')
		}
		space = false
		b.WriteByte(c)
	}
	for i := 0; i < len(src); i++ {
		c := src[i]
		switch {
		case c == '/' && i+1 < len(src) && src[i+1] == '*':
			end := bytes.Index(src[i+2:], []byte("*/"))
			if end < 0 {
				return b.String()
			}
			i += 2 + end + 1
			space = true
		case c == '/' && i+1 < len(src) && src[i+1] == '/':
			for i < len(src) && src[i] != '\n' {
				i++
			}
			space = true
		case c == '"' || c == '\'':
			put(c)
			for i++; i < len(src) && src[i] != c && src[i] != '\n'; i++ {
				b.WriteByte(src[i])
				if src[i] == '\\' && i+1 < len(src) {
					i++
					b.WriteByte(src[i])
				}
			}
			if i < len(src) {
				b.WriteByte(src[i])
			}
		case c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f' || c == '\v':
			space = true
		default:
			put(c)
		}
	}
	return b.String()
}

// The format of bytecode is the one its BC_VERSION names: a release whose
// opcodes, atoms, regexp bytecode or writer and reader of quickjs.c differ
// from those of an earlier release has another BC_VERSION, so that bytecode
// of another format is refused when it is read, never run as if it were of
// this one.
func TestBytecodeFormatHasItsVersion(t *testing.T) {
	hash, version := bytecodeFormatHash(t)
	if len(bytecodeFormats) == 0 {
		t.Fatalf("no bytecode formats: add {0x%x, %q, \"\", \"\"} to bytecodeFormats", version, hash)
	}
	for i, f := range bytecodeFormats {
		if i > 0 && f.version <= bytecodeFormats[i-1].version {
			t.Errorf("bytecodeFormats: version 0x%x after 0x%x, want them growing", f.version, bytecodeFormats[i-1].version)
		}
		if i < len(bytecodeFormats)-1 && f.release == "" {
			t.Errorf("bytecodeFormats: version 0x%x has no release, and only the last row may have none", f.version)
		}
		if i > 0 && f.hash == bytecodeFormats[i-1].hash && f.note == "" {
			t.Errorf("bytecodeFormats: versions 0x%x and 0x%x have the same hash, and 0x%x has no note that says what changed",
				bytecodeFormats[i-1].version, f.version, f.version)
		}
	}
	last := bytecodeFormats[len(bytecodeFormats)-1]
	switch {
	case version != last.version:
		t.Errorf("BC_VERSION is 0x%x, and the last row of bytecodeFormats in bytecode_format_test.go is 0x%x: "+
			"BC_VERSION is the version of the last row. For a change the hash cannot see, add {0x%x, %q, \"\", \"what changed\"}",
			version, last.version, version, hash)
	case hash == last.hash:
	case last.release == "":
		t.Errorf("the bytecode format changed: its hash is %s, and the last row of bytecodeFormats in bytecode_format_test.go has %s. "+
			"No release has version 0x%x yet: change the hash of that row to %q and keep BC_VERSION",
			hash, last.hash, last.version, hash)
	default:
		t.Errorf("the bytecode format changed: its hash is %s, and that of version 0x%x, which %s has, is %s. "+
			"Raise BC_VERSION in engine/quickjs.c to (0x80 | %d) and add {0x%x, %q, \"\", \"\"} to bytecodeFormats in bytecode_format_test.go, "+
			"so that bytecode of %s is refused",
			hash, last.version, last.release, last.hash, last.version&0x7f+1, last.version+1, hash, last.release)
	}
}

// Bytecode starts with BC_VERSION, and bytecode of another version, an earlier
// release of liustack/beastjs or upstream QuickJS, fails to load with an error
// that says to compile it again.
func TestBytecodeOfAnotherVersionFails(t *testing.T) {
	_, version := bytecodeFormatHash(t)
	m := newTestVM(t)
	b, err := m.Compile(bg, "v.js", "1 + 2")
	if err != nil {
		t.Fatal(err)
	}
	code := b.Bytes()
	b.Close()
	if int(code[0]) != version {
		t.Fatalf("bytecode starts with %d, want BC_VERSION %d", code[0], version)
	}
	for _, other := range []byte{5, 16, byte(version + 1)} {
		code[0] = other
		s := newSharedBytecode(t, code)
		_, err := m.EvalBytecode(bg, s)
		s.Close()
		want := fmt.Sprintf("SyntaxError: bytecode of version %d, and this build of beastjs reads version %d: compile the source again", other, version)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("version %d: got %v, want an error with %q", other, err, want)
		}
	}
}

// The hash of the format changes with each part it covers and with nothing
// but the code: a copy of the engine changed in one place hashes as the
// engine does only when the change is a comment, white space or CRLF.
func TestBytecodeFormatHashSeesEachPart(t *testing.T) {
	base, _ := bytecodeFormatHash(t)
	cases := []struct {
		name, file, old, new string
		same                 bool
	}{
		{"opcode", "quickjs-opcode.h", "DEF(     push_const, 5, 0, 1, const)", "DEF(     push_const, 5, 0, 1, atom)", false},
		{"atom", "quickjs-atom.h", "DEF(null, \"null\")", "DEF(null, \"null\")\nDEF(nul2, \"nul2\")", false},
		{"regexp opcode", "libregexp-opcode.h", "DEF(char, 3)", "DEF(char, 5)", false},
		{"regexp layout", "libregexp.c", "#define RE_HEADER_LEN 10", "#define RE_HEADER_LEN 12", false},
		{"writer", "quickjs.c", "bc_put_u8(s, BC_TAG_FUNCTION_BYTECODE);", "bc_put_u8(s, BC_TAG_MODULE);", false},
		{"short opcodes", "quickjs.c", "#define SHORT_OPCODES    1", "#define SHORT_OPCODES    0", false},
		{"mode", "quickjs.c", "#define JS_MODE_STRICT (1 << 0)", "#define JS_MODE_STRICT (1 << 5)", false},
		{"line table", "quickjs.c", "#define PC2LINE_RANGE    5", "#define PC2LINE_RANGE    6", false},
		{"closure type", "quickjs.c", "    JS_CLOSURE_ARG,", "    JS_CLOSURE_NEW,\n    JS_CLOSURE_ARG,", false},
		{"var kind", "quickjs.c", "    JS_VAR_CATCH,\n", "    JS_VAR_NEW,\n    JS_VAR_CATCH,\n", false},
		{"function kind", "quickjs.c", "    JS_FUNC_GENERATOR = (1 << 0),", "    JS_FUNC_GENERATOR = (1 << 2),", false},
		{"special object", "quickjs.c", "    OP_SPECIAL_OBJECT_THIS_FUNC,\n    OP_SPECIAL_OBJECT_NEW_TARGET,", "    OP_SPECIAL_OBJECT_NEW_TARGET,\n    OP_SPECIAL_OBJECT_THIS_FUNC,", false},
		{"define method", "regvm-bodies.h", "#define OP_DEFINE_METHOD_SETTER 2", "#define OP_DEFINE_METHOD_SETTER 3", false},
		{"comment", "libregexp.c", "#define RE_HEADER_LEN 10", "/* a comment */\n#define RE_HEADER_LEN 10 // and another", true},
		{"indent", "quickjs.c", "    JS_CLOSURE_ARG,", "\t\tJS_CLOSURE_ARG,", true},
		{"crlf", "quickjs.c", "\n", "\r\n", true},
	}
	files := map[string]bool{}
	for _, p := range bytecodeFormatParts {
		files[p.file] = true
	}
	for _, c := range cases {
		dir := t.TempDir()
		for f := range files {
			src, err := os.ReadFile(filepath.Join("engine", f))
			if err != nil {
				t.Fatal(err)
			}
			if f == c.file {
				if !bytes.Contains(src, []byte(c.old)) {
					t.Fatalf("%s: engine/%s has no %q", c.name, f, c.old)
				}
				n := 1
				if c.old == "\n" {
					n = -1
				}
				src = bytes.Replace(src, []byte(c.old), []byte(c.new), n)
			}
			if err := os.WriteFile(filepath.Join(dir, f), src, 0o644); err != nil {
				t.Fatal(err)
			}
		}
		hash, _ := bytecodeFormatHashIn(t, dir)
		if (hash == base) != c.same {
			t.Errorf("%s: the hash is the same: %v, want %v", c.name, hash == base, c.same)
		}
	}
}
