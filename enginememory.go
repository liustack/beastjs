// Copyright (c) 2026 The liustack/beastjs Authors.
// SPDX-License-Identifier: MIT
// Use of this source code is governed by the MIT license in LICENSE at the
// root of this repository.

//go:build (((linux && !android) || (darwin && !ios)) && (amd64 || arm64)) || (windows && (amd64 || arm64))

package beastjs // import "github.com/liustack/beastjs"

// Memory on the engine: what a VM holds, what it gives back, and the shared
// bytecode outside every VM.

import (
	"unsafe"

	"github.com/liustack/beastjs/internal/cengine"
	"github.com/liustack/beastjs/internal/hostmem"
	"github.com/liustack/beastjs/internal/vmtune"
)

// allocShared returns a copy of the bytes of a SharedBytecode in a read-only
// mapping outside every VM, which the engine of each VM that loads it reads
// in place (jsReadShared).
func allocShared(b []byte) (uintptr, error) {
	return hostmem.MapReadOnly(b)
}

// freeShared unmaps the n bytes of allocShared at p, which no VM reads any
// more.
func freeShared(p uintptr, n int) {
	if err := hostmem.UnmapReadOnly(p, n); err != nil {
		panic("beastjs: " + err.Error())
	}
}

// computeMemory returns what JS_ComputeMemoryUsage counts in the runtime of
// m, which it writes in the layout of vmtune.EngineMemory.
func (m *VM) computeMemory() (u vmtune.EngineMemory) {
	if m.entered == 0 {
		m.outer(func() { u = m.computeMemory() })
		return u
	}
	p := m.sp
	m.toEngine()
	cengine.JS_ComputeMemoryUsage(p+(unsafe.Sizeof(vmtune.EngineMemory{})+15)&^15, m.rt, p)
	m.inEngine--
	return *(*vmtune.EngineMemory)(addr(p))
}

// releaseMemory gives the free memory of m back to the OS, keeping keep
// bytes of it, and returns how many bytes it gave back: whole free chunks,
// the pages of free blocks and the shadow stack above its first part. What
// the OS refuses stays, and Close tries it again.
func (m *VM) releaseMemory(keep uintptr) (n uintptr) {
	if m.entered == 0 {
		m.outer(func() { n = m.releaseMemory(keep) })
		return n
	}
	m.toEngine()
	cengine.JS_ReleaseStart(m.sp, m.rt, keep)
	r, _ := m.h.Memory().Release(
		func() (uintptr, uintptr) { return cengine.JS_ReleaseNextChunk(m.sp, m.rt) },
		func() (uintptr, uintptr) { return cengine.JS_ReleaseNextRange(m.sp, m.rt) },
		0)
	m.inEngine--
	return r.Chunks + r.Pages + r.Stack
}
