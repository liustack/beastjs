// Copyright (c) 2026 The liustack/beastjs Authors.
// SPDX-License-Identifier: MIT
// Use of this source code is governed by the MIT license in LICENSE at the
// root of this repository.

package beastjs // import "github.com/liustack/beastjs"

import (
	"bytes"
	"context"
	"errors"
	"runtime"
	"slices"
	"sync"
	"sync/atomic"
)

// SharedBytecode is bytecode of [VM.Compile] that several VMs load with
// [VM.EvalSharedBytecode] from one copy. The source text of each function,
// which its toString returns, and the table that maps its bytecode to lines,
// which error stacks read, stay in that copy: a VM that loads it does not
// copy them into its own memory, as [VM.EvalBytecode] does. So they count
// once for the process, outside the memory of every VM: [Options.MemoryLimit]
// and [VM.MemorySize] do not count them. Everything else a VM reads from the
// bytecode, the code of its functions among it, is still its own.
//
// The copy lives outside Go's heap. It stays while the SharedBytecode is open
// or a VM that loaded it is: Close gives up the hold of the SharedBytecode,
// and each VM gives up its own when it is closed. The last of them frees it.
// A SharedBytecode dropped with no Close gives up its hold once Go collects
// it: Close frees the copy at once, where the collection may come much later.
//
// A SharedBytecode is safe for use by several goroutines at once, and so
// several VMs on several goroutines can load it at the same time.
type SharedBytecode struct {
	s *sharedBytes
}

// sharedBytes is the copy of a SharedBytecode, apart from it, so that the
// cleanup of a SharedBytecode Go collects can give up its hold.
type sharedBytes struct {
	mu sync.Mutex
	p  uintptr // the bytes, outside the Go heap, 0 once freed
	n  int
	// refs counts the holds on the bytes: the one of the SharedBytecode until
	// Close, and one for each VM that loaded it until that VM is closed.
	refs   int
	closed bool
	// checked is set once a VM read the bytes: that read held the code of every
	// function to the rule of the polls, and the bytes do not change, so the
	// loads after it do not scan the code again.
	checked atomic.Bool
}

// errSharedClosed is the error of loading a SharedBytecode after its Close.
var errSharedClosed = errors.New("beastjs: the shared bytecode is closed")

// NewSharedBytecode copies bytecode, which [SharedBytecode.Bytes] returned,
// once, for VMs to load. As with [VM.EvalBytecode], the bytecode is not
// checked, so it must not come from an untrusted source.
func NewSharedBytecode(bytecode []byte) (*SharedBytecode, error) {
	p, err := allocShared(bytecode)
	if err != nil {
		return nil, err
	}
	b := &SharedBytecode{&sharedBytes{p: p, n: len(bytecode), refs: 1}}
	runtime.AddCleanup(b, (*sharedBytes).close, b.s)
	return b, nil
}

// Len returns the size of the bytecode in bytes, the memory it takes once
// for the process.
func (b *SharedBytecode) Len() int { return b.s.n }

// Bytes returns a copy of the bytecode, for a program to store and load
// again with [NewSharedBytecode] in a process of the same build. It returns
// nil once b is closed.
func (b *SharedBytecode) Bytes() []byte {
	s := b.s
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil
	}
	return bytes.Clone(bytesAt(s.p, uintptr(s.n)))
}

// Close gives up the hold of b on its bytes: they are freed now if no VM that
// loaded them is open, or else when the last of them is closed. Loading b
// after Close fails. Closing b again does nothing.
func (b *SharedBytecode) Close() error {
	b.s.close()
	return nil
}

// close gives up the hold of the SharedBytecode, once.
func (s *sharedBytes) close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return
	}
	s.closed = true
	s.dropLocked()
}

// hold takes a hold on the bytes for a VM that loads them, unless b is
// closed or the VM holds them already (held).
func (b *SharedBytecode) hold(held bool) bool {
	s := b.s
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return false
	}
	if !held {
		s.refs++
	}
	return true
}

// drop gives up a hold that hold took, once the runtime of the VM, and every
// function in it that points into the bytes, is freed.
func (b *SharedBytecode) drop() {
	b.s.mu.Lock()
	defer b.s.mu.Unlock()
	b.s.dropLocked()
}

func (s *sharedBytes) dropLocked() {
	if s.refs--; s.refs > 0 {
		return
	}
	freeShared(s.p, s.n)
	s.p = 0
}

// EvalSharedBytecode is like [VM.EvalBytecode], but loads b without copying
// the source text and line tables of its functions into m (see
// [SharedBytecode]). m holds b until it is closed.
func (m *VM) EvalSharedBytecode(ctx context.Context, b *SharedBytecode) (r any, err error) {
	if err = m.enterCtx(ctx); err != nil {
		return nil, err
	}
	defer m.leave(&err)
	v, err := m.runShared(m.asyncWait(ctx), b)
	if err != nil {
		return nil, err
	}

	return m.value(v, true)
}

// EvalSharedBytecodeValue is like [VM.EvalBytecodeValue], but loads b as
// [VM.EvalSharedBytecode] does.
func (m *VM) EvalSharedBytecodeValue(ctx context.Context, b *SharedBytecode) (r Value, err error) {
	if err = m.enterCtx(ctx); err != nil {
		return r, err
	}
	defer m.leave(&err)
	v, err := m.runShared(m.asyncWait(ctx), b)
	if err != nil {
		return r, err
	}

	return Value{vm: m, v: v}, nil
}

// runShared reads b and runs it, inside a call into javascript (enter).
func (m *VM) runShared(wait context.Context, b *SharedBytecode) (jsValue, error) {
	// The functions read from b point into it until the runtime is freed, also
	// when the read fails half way, so m keeps its hold until Close: one hold,
	// however often m loads b.
	held := slices.Contains(m.shared, b)
	if !b.hold(held) {
		return exception, errSharedClosed
	}
	if !held {
		m.shared = append(m.shared, b)
	}
	flags := int32(readObjBytecode | readObjSharedDebug)
	checked := b.s.checked.Load()
	if checked {
		flags |= readObjPollsChecked
	}
	v := m.jsReadShared(b, flags)
	if !checked && !isException(v) {
		b.s.checked.Store(true)
	}
	return m.evalBytecode(wait, v)
}
