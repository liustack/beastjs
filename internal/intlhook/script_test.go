// Copyright (c) 2026 The liustack/beastjs Authors.
// SPDX-License-Identifier: MIT
// Use of this source code is governed by the MIT license in LICENSE at the
// root of this repository.

package intlhook

import (
	"sync"
	"testing"

	"github.com/liustack/beastjs"
)

func newVM(t *testing.T) *beastjs.VM {
	t.Helper()
	vm, err := beastjs.NewVM()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { vm.Close() })
	return vm
}

// load evaluates s on vm and frees what it gives.
func load(vm *beastjs.VM, s *Script) error {
	v, err := s.Load(vm)
	if err != nil {
		return err
	}
	v.Free()
	return nil
}

// TestCompileRetries checks that a failed compile is not kept: the next load
// compiles again. A good one is kept, and VMs starting together share it.
func TestCompileRetries(t *testing.T) {
	src := `syntax error(`
	s := &Script{Src: &src}
	vm := newVM(t)
	if err := load(vm, s); err == nil {
		t.Fatal("a script with a syntax error evaluated")
	}

	src = `globalThis.evaluated = (globalThis.evaluated || 0) + 1`
	if err := load(vm, s); err != nil {
		t.Fatalf("the compile was not retried: %v", err)
	}

	code := s.code
	if err := load(vm, s); err != nil {
		t.Fatal(err)
	}
	if s.code != code {
		t.Fatal("a good compile was not kept")
	}
	if got, err := vm.Eval(`evaluated`, beastjs.EvalGlobal); err != nil || got != 2 {
		t.Fatalf("evaluated %v times (%v), want 2", got, err)
	}

	src2 := `globalThis.evaluated = 1`
	s2 := &Script{Src: &src2}
	var wg sync.WaitGroup
	codes := make([]*beastjs.SharedBytecode, 8)
	for i := range codes {
		wg.Add(1)
		go func() {
			defer wg.Done()
			code, err := s2.Bytecode()
			if err != nil {
				t.Error(err)
			}
			codes[i] = code
		}()
	}
	wg.Wait()
	for _, code := range codes[1:] {
		if code != codes[0] {
			t.Fatal("VMs starting together compiled more than once")
		}
	}
}

// TestScriptForget checks that a VM that loaded a script keeps working after
// Forget, and that the next load compiles it again.
func TestScriptForget(t *testing.T) {
	src := `(function () { return 'made'; })`
	s := &Script{Src: &src}
	vm := newVM(t)
	f, err := s.Load(vm)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Free()
	code := s.code
	s.Forget()
	if got, err := f.Call(beastjs.UndefinedValue); err != nil || got != "made" {
		t.Fatalf("a function of a forgotten script gave %v, %v", got, err)
	}
	if err := load(newVM(t), s); err != nil {
		t.Fatal(err)
	}
	if s.code == code || s.code == nil {
		t.Fatal("the load after Forget did not compile again")
	}
}
