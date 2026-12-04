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
// BC_VERSION (engine/quickjs.c) and the hash bytecodeFormatHash gives for the
// engine of that format. A change to what the hash covers adds a row with a
// new BC_VERSION, and never edits a row.
var bytecodeFormats = []struct {
	version int
	hash    string
}{
	{0x91, "65773132fd65229def3d24c70159f921b5ebb85a205d1bff1f09aecf9a96cf3a"},
}

// bytecodeFormatFiles are the files that make the format of bytecode: the
// opcodes and their operands, the atoms the engine has from the start (the
// bytecode names them by number), the opcodes of a regexp and the layout of
// its bytecode and plan (a regexp literal is kept as its bytecode). Of
// quickjs.c only the writer and the reader count, from the line that starts
// with start to the one that holds end.
var bytecodeFormatFiles = []struct {
	name, start, end string
}{
	{name: "quickjs-opcode.h"},
	{name: "quickjs-atom.h"},
	{name: "libregexp-opcode.h"},
	{name: "libregexp.h"},
	{name: "libregexp.c"},
	{name: "quickjs.c", start: "/* binary object writer & reader */", end: "/* runtime functions & objects */"},
}

// bcVersionLine is the line of engine/quickjs.c that sets BC_VERSION: 0x80
// and the number of the format.
var bcVersionLine = regexp.MustCompile(`(?m)^#define BC_VERSION \(0x80 \| ([0-9]+)\)\n`)

// bytecodeFormatHash returns the SHA-256 of the C of the files of
// bytecodeFormatFiles, comments and the line of BC_VERSION left out and
// every run of white space taken as one space, in hex, and the version
// BC_VERSION sets.
func bytecodeFormatHash(t *testing.T) (string, int) {
	t.Helper()
	h := sha256.New()
	version := -1
	for _, f := range bytecodeFormatFiles {
		src, err := os.ReadFile(filepath.Join("engine", f.name))
		if err != nil {
			t.Fatal(err)
		}
		if f.start != "" {
			i := bytes.Index(src, []byte("\n"+f.start))
			j := bytes.Index(src, []byte(f.end))
			if i < 0 || j < i {
				t.Fatalf("engine/%s: no %q before %q", f.name, f.start, f.end)
			}
			src = src[i:j]
		}
		if f.name == "quickjs.c" {
			m := bcVersionLine.FindSubmatch(src)
			if m == nil {
				t.Fatalf("engine/quickjs.c: no line %q in the writer", "#define BC_VERSION (0x80 | N)")
			}
			n, err := strconv.Atoi(string(m[1]))
			if err != nil || n < 1 || n > 127 {
				t.Fatalf("engine/quickjs.c: BC_VERSION is 0x80 | %s, want 0x80 | 1 to 127", m[1])
			}
			version = 0x80 | n
			src = bcVersionLine.ReplaceAll(src, nil)
		}
		fmt.Fprintf(h, "%s\x00%s\x00", f.name, stripC(src))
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

// The format of bytecode is the one its BC_VERSION names: a change to the
// opcodes, the atoms, the regexp bytecode or the writer and reader of
// quickjs.c has a new BC_VERSION, so that bytecode of another format is
// refused when it is read, never run as if it were of this one.
func TestBytecodeFormatHasItsVersion(t *testing.T) {
	hash, version := bytecodeFormatHash(t)
	if len(bytecodeFormats) == 0 {
		t.Fatalf("no bytecode formats: add {0x%x, %q} to bytecodeFormats", version, hash)
	}
	for i, f := range bytecodeFormats {
		if i > 0 && f.version <= bytecodeFormats[i-1].version {
			t.Errorf("bytecodeFormats: version 0x%x after 0x%x, want them growing", f.version, bytecodeFormats[i-1].version)
		}
		for _, g := range bytecodeFormats[:i] {
			if f.hash == g.hash {
				t.Errorf("bytecodeFormats: versions 0x%x and 0x%x have the same hash", g.version, f.version)
			}
		}
	}
	last := bytecodeFormats[len(bytecodeFormats)-1]
	switch {
	case hash == last.hash && version == last.version:
	case hash == last.hash:
		t.Errorf("BC_VERSION is 0x%x, and the format is that of 0x%x: put BC_VERSION in engine/quickjs.c back to 0x%x", version, last.version, last.version)
	default:
		t.Errorf("the bytecode format changed: its hash is %s, and that of BC_VERSION 0x%x is %s. "+
			"Raise the number in BC_VERSION in engine/quickjs.c, then add {0x%x, %q} with the new version to bytecodeFormats in bytecode_format_test.go, "+
			"so that bytecode written before the change is refused",
			hash, last.version, last.hash, last.version+1, hash)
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
