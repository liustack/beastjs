// Copyright (c) 2026 The liustack/beastjs Authors.
// SPDX-License-Identifier: MIT
// Use of this source code is governed by the MIT license in LICENSE at the
// root of this repository.

package beastjs

import (
	"context"
	"sync"
)

// A builtinScript is javascript of Intl, Temporal or URL, compiled to
// bytecode once per process and loaded from one copy into every VM that
// needs it, as a SharedBytecode. The first VM that loads it checks
// its code, and the VMs after it skip the check, which took more than half
// of the time of an install when each VM read its own copy. It is compiled
// on a VM of its own: the VM that needs it may be short of memory, stack or time, and a
// compile there would fail for reasons that have nothing to do with the
// script. Its functions have no source and no debug information: they stand
// for built-ins, whose toString shows [native code]. A compile that fails is
// not kept, and the next load tries again.
type builtinScript struct {
	// Src is the javascript, read at each compile.
	Src *string

	mu   sync.Mutex
	code *SharedBytecode
}

// Bytecode returns the script compiled, compiling it the first time.
func (s *builtinScript) Bytecode() (*SharedBytecode, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.code != nil {
		return s.code, nil
	}
	vm, err := newBareVM()
	if err != nil {
		return nil, err
	}
	defer vm.Close()
	vm.setStrip(StripDebug)
	b, err := vm.Compile(context.Background(), *s.Src, EvalGlobal)
	if err != nil {
		return nil, err
	}
	code, err := NewSharedBytecode(b)
	if err != nil {
		return nil, err
	}
	s.code = code
	return code, nil
}

// Load evaluates the script on vm and returns what it evaluates to.
func (s *builtinScript) Load(vm *VM) (Value, error) {
	code, err := s.Bytecode()
	if err != nil {
		return Value{}, err
	}
	return vm.EvalSharedBytecodeValue(context.Background(), code)
}

// Forget drops the compiled script, so that the next load compiles it
// again, for the tests of a first compile. The VMs that loaded it keep
// their hold on it.
func (s *builtinScript) Forget() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.code != nil {
		s.code.Close()
		s.code = nil
	}
}
