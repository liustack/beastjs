// Copyright (c) 2026 The liustack/beastjs Authors.
// SPDX-License-Identifier: MIT
// Use of this source code is governed by the MIT license in LICENSE at the
// root of this repository.

// Package vmtune gives the programs and tests of this module what the API of
// package beastjs leaves out on purpose: raising or lowering the memory limit
// of a VM while it runs (internal/stress and the tests of package fmt),
// counting the jobs a VM has queued (internal/stress), and every count of
// the engine's memory, which changes with the engine. [beastjs.Options] sets
// the limit when the VM is made, a program that needs another limit makes
// another VM, and [beastjs.VM.MemoryUsage] gives the counts whose meaning
// stays. Package beastjs sets the functions at initialization. They take the
// *beastjs.VM as an any, as this package cannot import package beastjs,
// which imports it.
package vmtune // import "github.com/liustack/beastjs/internal/vmtune"

// MemoryLimit sets the most memory vm may take, in bytes. A limit below
// 128 KiB, and 0, count as 128 KiB. beastjs.NoLimit is none.
var MemoryLimit func(vm any, limit int64)

// PendingJobs runs the jobs queued in vm, as VM.RunUntilIdle does but
// applying no result of an async Go function and waiting for none, and
// returns how many ran. A check that a stop left no job calls it.
var PendingJobs func(vm any) (n int, err error)

// Memory returns what the engine counts in vm, walking every object. It is
// the zero EngineMemory after Close. As with VM.MemoryUsage, no other
// goroutine may use vm meanwhile.
var Memory func(vm any) EngineMemory

// EngineMemory is JSMemoryUsage of engine/quickjs.h, which the engine
// writes in place: the fields keep its order. Sizes are in bytes.
type EngineMemory struct {
	// MallocSize is what the allocations take, MallocLimit the limit (-1 for
	// none), and MemoryUsedSize what the objects below take, counted one by
	// one.
	MallocSize, MallocLimit, MemoryUsedSize int64
	MallocCount, MemoryUsedCount            int64
	AtomCount, AtomSize, StrCount, StrSize  int64
	ObjCount, ObjSize, PropCount, PropSize  int64
	ShapeCount, ShapeSize                   int64
	// The functions of javascript, their bytecode and their line tables.
	JSFuncCount, JSFuncSize, JSFuncCodeSize int64
	JSFuncPC2LineCount, JSFuncPC2LineSize   int64
	// CFuncCount counts the functions of the engine and of Go. FastArrayCount
	// counts the arrays that keep their elements in a plain list, and
	// FastArrayElements those elements.
	CFuncCount, ArrayCount, FastArrayCount, FastArrayElements int64
	// ArrayBuffers and typed arrays.
	BinaryObjectCount, BinaryObjectSize int64
	// What the VM took from the system, its limit (0 for none), in how many
	// chunks, and the bytes offered back to the system so far.
	Footprint, FootprintLimit, ChunkCount, ReleaseCandidate int64
	// The register code the engine made for the functions that ran, at the
	// first call of each, kept as long as the function: how many functions
	// and its bytes. JSFuncCodeSize is the bytecode alone. MemoryUsedSize
	// counts both. FreeSize is VM.MemoryFree: the bytes of MallocSize no
	// block in use holds.
	RegisterCodeCount, RegisterCodeSize, FreeSize int64
}
