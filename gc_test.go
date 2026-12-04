// Copyright (c) 2026 The liustack/beastjs Authors.
// SPDX-License-Identifier: MIT
// Use of this source code is governed by the MIT license in LICENSE at the
// root of this repository.

package beastjs // import "github.com/liustack/beastjs"

import (
	"errors"
	"strings"
	"testing"
)

// mallocSize is malloc_size as JS_ComputeMemoryUsage reports it, without a GC.
func mallocSize(m *VM) int64 {
	return m.MemoryUsage().MallocSize
}

// TestRunGC pins that RunGC frees objects in reference cycles, that
// MemorySize follows what the runtime takes, and that RunGC leaves alone a
// threshold that turns the GC of the engine off.
func TestRunGC(t *testing.T) {
	m := newGCVM(t)
	off := int64(NoLimit) // no GC but the one RunGC runs, and RunGC keeps it so
	m.SetGCThreshold(off)
	m.GC(bg, FullGC)
	live := m.MemorySize()
	if live == 0 || live != mallocSize(m) {
		t.Fatalf("MemorySize %d, malloc_size %d", live, mallocSize(m))
	}

	if _, err := m.Eval(bg, "garbage(20000)"); err != nil {
		t.Fatal(err)
	}
	grown := m.MemorySize()
	if grown != mallocSize(m) {
		t.Fatalf("MemorySize %d, malloc_size %d", grown, mallocSize(m))
	}
	if grown < live+1<<20 {
		t.Fatalf("20000 cycles took %d bytes, expected at least 1 MiB", grown-live)
	}

	m.GC(bg, FullGC)
	if got := m.MemorySize(); got > live+64<<10 {
		t.Fatalf("after RunGC the runtime takes %d bytes, %d before the cycles", got, live)
	}
	if got := m.GCThreshold(); got != off {
		t.Fatalf("RunGC set the GC threshold to %d, expected %d that turns the GC off", got, off)
	}
}

// collectable is the memory a GC sets the threshold from: MemorySize without
// the register stack (JS_RegvmStat 9), which counts under the limit but
// which no GC can free.
func collectable(m *VM) int64 {
	return m.MemorySize() - int64(regvmStat(m, 9))
}

// TestRunGCSetsTheThreshold pins that RunGC sets the GC threshold to 1.5 times
// what it left, without the register stack, as the GC the engine runs by
// itself does, whatever the threshold was.
func TestRunGCSetsTheThreshold(t *testing.T) {
	m := newGCVM(t)
	for _, before := range []int64{1, 1 << 20, 1 << 40} {
		m.SetGCThreshold(before)
		m.GC(bg, FullGC)
		live := collectable(m)
		if got, want := m.GCThreshold(), live+live/2; got != want {
			t.Fatalf("after RunGC with the threshold at %d: GCThreshold %d, want %d, 1.5 times the %d bytes left", before, got, want, live)
		}
	}
}

// TestGCThreshold pins that GCThreshold returns what SetGCThreshold set until
// the engine runs a GC by itself, which sets the threshold to 1.5 times what
// the GC left, without the register stack.
func TestGCThreshold(t *testing.T) {
	m := newGCVM(t)
	m.GC(bg, FullGC)
	live := m.MemorySize()
	set := live + 1<<20
	m.SetGCThreshold(set)
	if got := m.GCThreshold(); got != set {
		t.Fatalf("GCThreshold %d, SetGCThreshold set %d", got, set)
	}
	// No object, no GC.
	if _, err := m.Eval(bg, "1 + 1"); err != nil {
		t.Fatal(err)
	}
	if got := m.GCThreshold(); got != set {
		t.Fatalf("GCThreshold %d after a script that made no object, SetGCThreshold set %d", got, set)
	}

	// Each GC the engine runs leaves about live bytes besides the register
	// stack, so it sets the threshold to about 1.5 live, below set. live is
	// taken after a GC: before one, MemorySize also counts the blocks a
	// script freed into the allocator's front cache, which every GC gives
	// back (8.8 KB after "1 + 1"), so that a GC may leave less than it.
	m.GC(bg, FullGC)
	live = collectable(m)
	m.SetGCThreshold(set)
	if _, err := m.Eval(bg, "garbage(100000)"); err != nil {
		t.Fatal(err)
	}
	got := m.GCThreshold()
	if got == set {
		t.Fatal("the engine ran no GC over 100000 cycles past the threshold")
	}
	if lo, hi := live+live/2, live+live/2+(live+live/2)/4; got < lo || got > hi {
		t.Fatalf("after the engine's GC the threshold is %d, expected 1.5 times what was left (%d to %d)", got, lo, hi)
	}
}

// SetGCThreshold takes the bytes as an int64 and NoLimit for none, which
// GCThreshold gives back, and refuses any other negative number, changing
// nothing. A closed VM is ErrClosed.
func TestGCThresholdNoLimit(t *testing.T) {
	m := newGCVM(t)
	if err := m.SetGCThreshold(NoLimit); err != nil {
		t.Fatal(err)
	}
	if got := m.GCThreshold(); got != NoLimit {
		t.Fatalf("GCThreshold %d after SetGCThreshold(NoLimit)", got)
	}
	m.GC(bg, FullGC)
	if got := m.GCThreshold(); got != NoLimit {
		t.Fatalf("GCThreshold %d after a full GC, want NoLimit kept", got)
	}
	if err := m.SetGCThreshold(1 << 20); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []int64{-2, -1 << 40} {
		if err := m.SetGCThreshold(bad); err == nil || !strings.Contains(err.Error(), "NoLimit") {
			t.Errorf("SetGCThreshold(%d): %v, want an error that names NoLimit", bad, err)
		}
	}
	if got := m.GCThreshold(); got != 1<<20 {
		t.Errorf("GCThreshold %d after refused values, want %d", got, 1<<20)
	}
	if got := m.MemoryUsage().MallocLimit; got != DefaultMemoryLimit {
		t.Errorf("MallocLimit %d", got)
	}
	m.Close()
	if err := m.SetGCThreshold(1 << 20); !errors.Is(err, ErrClosed) {
		t.Errorf("SetGCThreshold after Close: %v", err)
	}
	if got := m.GCThreshold(); got != 0 {
		t.Errorf("GCThreshold %d after Close", got)
	}
}
