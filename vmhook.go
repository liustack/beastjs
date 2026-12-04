// Copyright (c) 2026 The liustack/beastjs Authors.
// SPDX-License-Identifier: MIT
// Use of this source code is governed by the MIT license in LICENSE at the
// root of this repository.

package beastjs // import "github.com/liustack/beastjs"

import (
	"context"
	"errors"
	"unsafe"

	"github.com/liustack/beastjs/internal/hostmem"
	"github.com/liustack/beastjs/internal/tifahook"
	"github.com/liustack/beastjs/internal/vmhook"
	"github.com/liustack/beastjs/internal/vmtune"
)

// The functions of internal/vmhook, with which the Go functions of Intl,
// Temporal, URL and package fmt keep the limits of the VM that called them.
func init() {
	vmhook.Stop = func(vm any) bool { return hookVM(vm).goStop() }
	vmhook.Room = func(vm any) int64 { return hookVM(vm).goRoom() }
	vmhook.OutOfMemory = func(vm any) { hookVM(vm).goOutOfMemory() }
	vmhook.Chars = func(args any, i int) ([]byte, []uint16, func(), bool) { return hookArgs(args).chars(i) }
	vmhook.LongWTF8 = func(args any, i int) (string, func(), bool) { return hookArgs(args).longWTF8(i) }
	vmhook.Take = func(vm any, size int) (unsafe.Pointer, func(), bool) { return hookVM(vm).goTake(size) }
}

// The functions of internal/tifahook, with which package tifa makes the
// functions of the engine that do the work of React and emotion.
func init() {
	tifahook.EscapeText = func(vm any, name string) error { return vm.(*VM).registerEscapeText(name) }
	tifahook.CopyProps = func(vm any, name string) error { return vm.(*VM).registerCopyProps(name) }
	tifahook.StartTag = func(vm any, name string) error { return vm.(*VM).registerStartTag(name) }
	tifahook.EndTag = func(vm any, name string) error { return vm.(*VM).registerEndTag(name) }
	tifahook.Murmur2 = func(vm any) (any, error) { return vm.(*VM).newMurmur2Function() }
}

// defineLazy defines the property name of obj, an object of m, as a data
// property, writable, configurable and not enumerable, as a built-in has,
// whose value the engine makes at its first read, write or define by calling
// make, a function, with no argument (JS_DefineLazyProperty). A script that
// only names it as a global variable does not make it. It returns false, and
// defines nothing, when obj is not an ordinary extensible object or already
// has name.
func (m *VM) defineLazy(obj Value, name string, make Value) (bool, error) {
	defer m.unclaim(m.holdOpen())
	if err := m.usable(); err != nil {
		return false, err
	}
	if obj.vm != m || make.vm != m {
		return false, errors.New("beastjs: a value of another VM")
	}
	atom, err := m.jsNewAtom(name)
	if err != nil {
		return false, err
	}
	if atom == atomNull {
		return false, m.errFromException()
	}
	defer m.jsFreeAtom(atom)
	switch m.jsDefineLazyProperty(obj.v, atom, make.v, propWritable|propConfigurable) {
	case 1:
		return true, nil
	case 0:
		return false, nil
	}
	return false, m.errFromException()
}

// hookVM is the VM a function of vmhook was given, which has to be running a
// Go function that javascript called.
func hookVM(vm any) *VM {
	m := vm.(*VM)
	if m.host == 0 {
		panic("beastjs: a function of internal/vmhook outside a Go function called from javascript")
	}
	return m
}

// goStop is vmhook.Stop.
func (m *VM) goStop() bool {
	if !m.h.Stopping() {
		return m.uncatchablePending()
	}
	if !m.uncatchablePending() {
		// What the engine throws where it reads the interrupt flag.
		m.jsThrowError(errorKindInternal, "interrupted")
		m.jsSetUncatchableException(true)
	}
	return true
}

// goRoom is vmhook.Room.
func (m *VM) goRoom() int64 {
	if m.memoryLimit == 0 {
		return -1
	}
	// What the calls of async functions in flight hold is not given back
	// on pressure, as the block m keeps is.
	if n := m.jsGetMemorySize() + uintptr(m.asyncBytes); n < m.memoryLimit {
		return int64(m.memoryLimit - n)
	}
	return 0
}

// A Go function that javascript called takes the memory for a long input or
// output of its call from goTake: from hostmem.BlockMin bytes, a block mapped
// from the OS outside Go's heap, which a stop can end the call in while it is
// filled (docs/internals/changes/uncatchable.md). The VM keeps the last block given
// back, of at most keepMax bytes, for the next call that takes one, which
// finds its pages in memory: the OS hands over the pages of a new block one
// at a time as they are written, 25 to 40 ms for 16 MiB on the virtual M1
// of GitHub's macos-15 runner, at every call. The memory limit counts the
// block kept with the engine's own memory (keep.Hold): a VM keeps a block
// only when it fits under the limit, and an allocation of the engine that
// needs the room of the block has it given back first (goPressure). m gives
// the block back to the OS after keepIdle calls that took none, at
// setMemoryLimit when it no longer fits, and at Close.
const (
	keepMax  = 32 << 20
	keepIdle = 16
)

// goTake is vmhook.Take: size bytes, cleared, and the function that gives
// them back to m.keep. It is false, with the error that ends the call
// pending, when the call is to stop or the OS refuses the memory.
func (m *VM) goTake(size int) (unsafe.Pointer, func(), bool) {
	b, give, stopped, err := hostmem.TakeKept[byte](&m.keep, size, m.goStop)
	switch {
	case err != nil:
		m.goOutOfMemory()
		return nil, nil, false
	case stopped:
		return nil, nil, false
	}
	return unsafe.Pointer(unsafe.SliceData(b)), give, true
}

// mayKeep reports whether m.keep may keep a block of size bytes: when m is
// not broken and the block fits under its memory limit with the memory of
// the engine.
func (m *VM) mayKeep(size uintptr) bool {
	if m.abandoned() {
		// A give in the unwind of a panic out of the engine: the block
		// goes back to the OS, and the engine is not asked its size.
		return false
	}
	if m.memoryLimit == 0 {
		return true
	}
	n := m.jsGetMemorySize() + uintptr(m.asyncBytes)
	return n <= m.memoryLimit && size <= m.memoryLimit-n
}

// goPressure answers the engine asking, in an allocation that needs the room,
// for the block m keeps (gohost.CallMemoryPressure): the block goes back to
// the OS, and goPressure returns what m still holds, a block it is clearing
// for a call included, and what the calls of async functions in flight are
// charged (charge in async.go), which it cannot give back. When the OS refuses the block, m keeps it, the
// allocation fails as out of memory, and Close tries the block again.
func (m *VM) goPressure(uintptr) uintptr {
	// An error of the OS leaves the block kept, and Close reports it.
	_ = m.keep.TryRelease()
	return m.keep.Held() + uintptr(m.asyncBytes)
}

// goOutOfMemory is vmhook.OutOfMemory.
func (m *VM) goOutOfMemory() {
	if !m.uncatchablePending() {
		m.jsThrowOutOfMemory()
	}
}

// longWTF8 is vmhook.LongWTF8.
func (a Args) longWTF8(i int) (string, func(), bool) {
	switch v := a.arg(i); tag(v) {
	case tagString, tagStringRope:
		return a.vm.argBlock(v, true)
	}
	return "", func() {}, false
}

// hookArgs is the Args a function of vmhook was given, of a Go function that
// javascript called and that is running.
func hookArgs(args any) Args {
	a := args.(Args)
	hookVM(a.vm)
	return a
}

// The functions of internal/vmtune, with which the programs of this module
// change the limits of a VM they tune while it runs, count its jobs and
// read every count of its memory.
func init() {
	vmtune.MemoryLimit = func(vm any, limit uintptr) { vm.(*VM).setMemoryLimit(limit) }
	vmtune.PendingJobs = func(vm any) (int, error) { return vm.(*VM).runPending(context.Background()) }
	vmtune.Memory = func(vm any) vmtune.EngineMemory { return vm.(*VM).engineMemory() }
}
