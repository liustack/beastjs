// Copyright (c) 2026 The liustack/beastjs Authors.
// SPDX-License-Identifier: MIT
// Use of this source code is governed by the MIT license in LICENSE at the
// root of this repository.

package beastjs // import "github.com/liustack/beastjs"

import "errors"

// MemoryUsage is what a VM holds, as its engine counts it (see
// [VM.MemoryUsage]). Sizes are in bytes.
type MemoryUsage struct {
	// MallocSize is what the VM's allocations take, which [VM.MemorySize]
	// returns too, and MallocCount how many there are. MallocLimit is the
	// limit of [Options.MemoryLimit], -1 for none.
	MallocSize, MallocLimit, MallocCount int64
	// MemoryUsedSize and MemoryUsedCount are what the objects below take,
	// counted one by one.
	MemoryUsedSize, MemoryUsedCount int64

	AtomCount, AtomSize int64
	StrCount, StrSize   int64
	ObjCount, ObjSize   int64
	PropCount, PropSize int64
	ShapeCount          int64
	ShapeSize           int64
	// The functions of javascript, their bytecode and their line tables.
	JSFuncCount, JSFuncSize, JSFuncCodeSize int64
	JSFuncPC2LineCount, JSFuncPC2LineSize   int64
	// Functions of the engine and of Go.
	CFuncCount int64
	// ArrayCount counts the arrays, FastArrayCount those that keep their
	// elements in a plain list, and FastArrayElements those elements.
	ArrayCount, FastArrayCount, FastArrayElements int64
	// ArrayBuffers and typed arrays.
	BinaryObjectCount, BinaryObjectSize int64

	// What the VM took from the system, its limit (0 for none), in how many
	// chunks, and the bytes [VM.ReleaseMemory] offered back so far.
	Footprint, FootprintLimit, Chunks, ReleaseCandidate int64

	// The register code the engine made for the functions that ran, at the
	// first call of each, kept as long as the function: how many functions
	// and its bytes. JSFuncCodeSize is the bytecode alone. MemoryUsedSize
	// counts both.
	RegisterCodeCount, RegisterCodeSize int64
	// FreeSize is [VM.MemoryFree]: the bytes of MallocSize no block in use
	// holds.
	FreeSize int64
}

// MemoryUsage returns what m holds, in more detail than [VM.MemorySize]. It
// walks every object, so it is for measurements, not for a hot path. Run a
// full [VM.GC] first to leave out what javascript can no longer reach.
//
// As with SetGCThreshold, no other goroutine may use m meanwhile (see [VM]).
// After Close it is the zero MemoryUsage.
func (m *VM) MemoryUsage() MemoryUsage {
	defer m.unclaim(m.holdOpen())
	if m.h == nil {
		return MemoryUsage{}
	}
	return m.memoryUsage()
}

// ReleaseMemory gives the memory that m keeps free back to the system, and
// returns released, the bytes it gave back this time. The objects of m stay as
// they are. Call it when m has done a large piece of work, such as after
// loading a bundle or after a full [VM.GC]: the memory comes back when m needs
// it again.
//
// It returns an error while m runs javascript, as from a Go function that
// javascript called, [ErrClosed] after Close and [ErrBroken] after a kill.
// As with SetGCThreshold, no other goroutine may use m meanwhile (see [VM]).
func (m *VM) ReleaseMemory() (released uintptr, err error) {
	defer m.unclaim(m.holdOpen())
	if err := m.usable(); err != nil {
		return 0, err
	}
	if m.depth != 0 {
		return 0, errors.New("beastjs: ReleaseMemory while the VM runs javascript")
	}

	return m.releaseMemory(0), nil
}
