// Copyright (c) 2026 The liustack/beastjs Authors.
// SPDX-License-Identifier: MIT
// Use of this source code is governed by the MIT license in LICENSE at the
// root of this repository.

package beastjs // import "github.com/liustack/beastjs"

import (
	"errors"

	"github.com/liustack/beastjs/internal/vmtune"
)

// MemoryUsage is what a VM holds (see [VM.MemoryUsage]). Sizes are in bytes.
type MemoryUsage struct {
	// MallocSize is what the VM's allocations take, which [VM.MemorySize]
	// returns too, and MallocCount how many there are. MallocLimit is the
	// limit of [Options.MemoryLimit], [NoLimit] for none.
	MallocSize, MallocLimit, MallocCount int64
	// MemoryUsedSize is what the objects, strings, functions and code of the
	// VM take, counted one by one: less than MallocSize, which counts the
	// engine's own allocations too.
	MemoryUsedSize int64
	// Footprint is the memory the VM took from the system and holds now,
	// MallocSize and the free memory around it.
	Footprint int64

	// The objects of javascript, arrays and functions among them, and the
	// bytes they take.
	ObjCount, ObjSize int64
	// The strings and the bytes they take, apart from the names of
	// properties and the strings written in the source, which the engine
	// keeps once each.
	StrCount, StrSize int64
	// ArrayCount counts the arrays.
	ArrayCount int64
	// JSFuncCount counts the functions of javascript the VM compiled and
	// keeps, once for each function in the source however many closures it
	// made.
	JSFuncCount int64
}

// MemoryUsage returns what m holds, in more detail than [VM.MemorySize]. It
// walks every object, so it is for measurements, not for a hot path. Run a
// full [VM.GC] first to leave out what javascript can no longer reach.
// After Close it is the zero MemoryUsage, and after a kill it panics, as it
// walks the objects (see [ErrBroken]).
func (m *VM) MemoryUsage() MemoryUsage {
	e := m.engineMemory()
	return MemoryUsage{
		MallocSize:     e.MallocSize,
		MallocLimit:    e.MallocLimit,
		MallocCount:    e.MallocCount,
		MemoryUsedSize: e.MemoryUsedSize,
		Footprint:      e.Footprint,
		ObjCount:       e.ObjCount,
		ObjSize:        e.ObjSize,
		StrCount:       e.StrCount,
		StrSize:        e.StrSize,
		ArrayCount:     e.ArrayCount,
		JSFuncCount:    e.JSFuncCount,
	}
}

// engineMemory returns every count of the engine's memory in m (see
// internal/vmtune), the zero EngineMemory after Close.
func (m *VM) engineMemory() vmtune.EngineMemory {
	defer m.unclaim(m.holdOpen())
	if m.h == nil {
		return vmtune.EngineMemory{}
	}
	return m.computeMemory()
}

// ReleaseMemory gives the memory that m keeps free back to the system, and
// returns released, the bytes it gave back this time: each call counts again
// what was given back already and is still free, such as the unused part of
// the stack, so released is not what this call alone gave back. The objects
// of m stay as they are. Call it when m has done a large piece of work, such as after
// loading a bundle or after a full [VM.GC]: the memory comes back when m needs
// it again.
//
// In an amd64 program that Rosetta runs on a Mac with Apple silicon, it gives
// back whole free chunks only: macOS loses memory there when asked to take
// single pages back.
//
// It returns an error while m runs javascript, as from a Go function that
// javascript called, [ErrClosed] after Close and [ErrBroken] after a kill.
func (m *VM) ReleaseMemory() (released int64, err error) {
	defer m.unclaim(m.holdOpen())
	if err := m.usable(); err != nil {
		return 0, err
	}
	if m.depth != 0 {
		return 0, errors.New("beastjs: ReleaseMemory while the VM runs javascript")
	}

	return int64(m.releaseMemory(0)), nil
}
