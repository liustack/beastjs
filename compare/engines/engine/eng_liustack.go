// Copyright (c) 2026 The liustack/beastjs Authors.
// SPDX-License-Identifier: MIT
// Use of this source code is governed by the MIT license in LICENSE at the
// root of this repository.

//go:build eng_liustack || eng_liustackpolyfill

package engine

import (
	"context"
	"errors"
	"sync/atomic"
	"time"

	"github.com/liustack/beastjs"
)

// liustackName, liustackNotes and registerGoPackages are the part that differs
// between the two builds of the adapter: eng_liustack_own.go (liustack-beastjs,
// with the Go packages next to the engine) and eng_liustack_bare.go
// (liustack-beastjs-polyfill, the bare engine).
func init() {
	register(&Engine{
		Name:           liustackName,
		Module:         "github.com/liustack/beastjs",
		New:            newLiustack,
		SharedPrograms: true,
		CompileShared:  compileLiustack,
		Interrupt:      true,
		MemoryLimit:    true,
		Modules:        true,
		Notes: append([]string{
			"Scripts are compiled to bytecode with VM.Compile and run with EvalBytecode.",
		}, liustackNotes...),
	})
}

// liustackVM is a VM, and the cancel of the context of the call it runs, which
// Interrupt calls from another goroutine.
type liustackVM struct {
	vm     *beastjs.VM
	cancel atomic.Pointer[context.CancelFunc]
}

// ctx returns the context of the next call, which Interrupt cancels, and
// the function that ends it once the call returns.
func (v *liustackVM) ctx() (context.Context, func()) {
	ctx, cancel := context.WithCancel(context.Background())
	v.cancel.Store(&cancel)
	return ctx, func() { v.cancel.Store(nil); cancel() }
}

// newBeastVM makes a VM with no memory limit and no timeout, as the other
// engines have none: the harness stops a run with Interrupt. memory is the
// memory limit in bytes when above 0, and at least 128 KiB, the least a VM
// takes.
func newBeastVM(memory int64) (*beastjs.VM, error) {
	limit := int64(beastjs.NoLimit)
	if memory > 0 {
		limit = max(memory, 128<<10)
	}
	return beastjs.NewVM(&beastjs.Options{MemoryLimit: limit, Timeout: beastjs.NoLimit})
}

// compileVM is the VM that compiles shared programs. Bytecode is
// independent of the VM that made it.
var compileVM *beastjs.VM

func compileLiustack(name, src string) (Program, error) {
	if compileVM == nil {
		var err error
		if compileVM, err = newBeastVM(0); err != nil {
			return nil, err
		}
	}
	b, err := compileVM.Compile(context.Background(), src, beastjs.EvalGlobal)
	if err != nil {
		return nil, qjsErr(err, true)
	}
	return b, nil
}

func newLiustack(o Options) (VM, error) {
	vm, err := newBeastVM(o.MemoryLimit)
	if err != nil {
		return nil, err
	}
	pr := o.Print
	if err := vm.RegisterFunc("__jsbench_print", func(s string) {
		if pr != nil {
			pr(s)
		}
	}, false); err != nil {
		vm.Close()
		return nil, err
	}
	if _, err := vm.Eval(context.Background(), PrintShim, beastjs.EvalGlobal); err != nil {
		vm.Close()
		return nil, err
	}
	if o.Clock {
		start := time.Now()
		if err := vm.RegisterFunc("__jsbench_now", func() float64 {
			return float64(time.Since(start).Nanoseconds()) / 1e6
		}, false); err != nil {
			vm.Close()
			return nil, err
		}
	}
	if o.Intl {
		if err := registerGoPackages(vm); err != nil {
			vm.Close()
			return nil, err
		}
	}
	// liustack-beastjs loads no modules: an import of o.ModuleDir fails.
	return &liustackVM{vm: vm}, nil
}

func qjsErr(err error, compile bool) error {
	var e *beastjs.Error
	if errors.As(err, &e) {
		return &JSError{Name: e.Name, Message: e.Message, Compile: compile}
	}
	return Classify(err, compile)
}

func (v *liustackVM) Eval(name, src string) (string, error) {
	ctx, done := v.ctx()
	defer done()
	r, err := v.vm.Eval(ctx, src, beastjs.EvalGlobal)
	if err != nil {
		return "", qjsErr(err, false)
	}
	return Str(r), nil
}

func (v *liustackVM) Compile(name, src string) (Program, error) {
	ctx, done := v.ctx()
	defer done()
	b, err := v.vm.Compile(ctx, src, beastjs.EvalGlobal)
	if err != nil {
		return nil, qjsErr(err, true)
	}
	return b, nil
}

func (v *liustackVM) Run(p Program) (string, error) {
	ctx, done := v.ctx()
	defer done()
	r, err := v.vm.EvalBytecode(ctx, p.([]byte))
	if err != nil {
		return "", qjsErr(err, false)
	}
	return Str(r), nil
}

func (v *liustackVM) Call(fn string) (string, error) {
	ctx, done := v.ctx()
	defer done()
	r, err := v.vm.Call(ctx, fn)
	if err != nil {
		return "", qjsErr(err, false)
	}
	return Str(r), nil
}

func (v *liustackVM) RunJobs() error {
	ctx, done := v.ctx()
	defer done()
	_, err := v.vm.ExecutePendingJobs(ctx)
	if err != nil {
		return qjsErr(err, false)
	}
	return nil
}

func (v *liustackVM) EvalModule(name, src string) error {
	ctx, done := v.ctx()
	defer done()
	_, err := v.vm.Eval(ctx, src, beastjs.EvalModule)
	if err != nil {
		return qjsErr(err, false)
	}
	_, err = v.vm.ExecutePendingJobs(ctx)
	if err != nil {
		return qjsErr(err, false)
	}
	return nil
}

func (v *liustackVM) Interrupt() {
	if c := v.cancel.Load(); c != nil {
		(*c)()
	}
}
func (v *liustackVM) Close() { v.vm.Close() }
