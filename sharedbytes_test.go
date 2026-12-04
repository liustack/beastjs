// Copyright (c) 2026 The liustack/beastjs Authors.
// SPDX-License-Identifier: MIT
// Use of this source code is governed by the MIT license in LICENSE at the
// root of this repository.

package beastjs // import "github.com/liustack/beastjs"

import (
	"bytes"
	"runtime"
	"testing"

	"github.com/liustack/beastjs/internal/hostmem"
)

// Bytes returns a copy of the bytecode, which NewSharedBytecode loads again,
// until Close.
func TestSharedBytecodeBytes(t *testing.T) {
	m := newTestVM(t)
	b, err := m.Compile(bg, "", `globalThis.n = 6 * 7`)
	if err != nil {
		t.Fatal(err)
	}
	code, err := m.compileBytes(bg, evalName, `globalThis.n = 6 * 7`, evalGlobal)
	if err != nil {
		t.Fatal(err)
	}
	got := b.Bytes()
	if !bytes.Equal(got, code) {
		t.Fatalf("Bytes gave %d bytes, not the %d of the bytecode", len(got), len(code))
	}
	got[0] ^= 0xff
	if again := b.Bytes(); !bytes.Equal(again, code) {
		t.Fatal("a change to what Bytes returned changed the bytecode")
	}
	b2, err := NewSharedBytecode(b.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	defer b2.Close()
	if _, err := m.EvalBytecode(bg, b2); err != nil {
		t.Fatal(err)
	}
	wantEval(t, m, `n`, 42)
	b.Close()
	if got := b.Bytes(); got != nil {
		t.Fatalf("Bytes after Close gave %d bytes", len(got))
	}
}

// A SharedBytecode dropped with no Close is freed once Go collects it, and
// one a VM loaded only once that VM is closed too.
func TestSharedBytecodeDropped(t *testing.T) {
	m := newTestVM(t)
	code, err := m.compileBytes(bg, evalName, `globalThis.n = 1`, evalGlobal)
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := NewVM(nil)
	if err != nil {
		t.Fatal(err)
	}
	before := hostmem.ProcessTotals().ReadOnly
	size := int64(hostmem.ReadOnlySize(len(code)))
	func() {
		for range 4 {
			if _, err := NewSharedBytecode(code); err != nil {
				t.Fatal(err)
			}
		}
		b, err := NewSharedBytecode(code)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := loaded.EvalBytecode(bg, b); err != nil {
			t.Fatal(err)
		}
	}()
	if got := hostmem.ProcessTotals().ReadOnly - before; got != 5*size {
		t.Fatalf("%d bytes mapped for 5, want %d", got, 5*size)
	}
	waitReadOnly := func(want int64) {
		t.Helper()
		for range 20 {
			runtime.GC()
			if hostmem.ProcessTotals().ReadOnly-before == want {
				return
			}
		}
		t.Fatalf("%d bytes still mapped, want %d", hostmem.ProcessTotals().ReadOnly-before, want)
	}
	waitReadOnly(size)
	if err := loaded.Close(); err != nil {
		t.Fatal(err)
	}
	waitReadOnly(0)
}
