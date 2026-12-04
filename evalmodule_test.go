// Copyright (c) 2026 The liustack/beastjs Authors.
// SPDX-License-Identifier: MIT
// Use of this source code is governed by the MIT license in LICENSE at the
// root of this repository.

package beastjs // import "github.com/liustack/beastjs"

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

// EvalModule runs a module to its end, its top-level await and the async Go
// functions it waits for too, and a later module imports it by its name.
func TestEvalModule(t *testing.T) {
	m := newTestVM(t)
	mustAsync(t, m, "load", func(ctx context.Context, name string) (string, error) {
		time.Sleep(5 * time.Millisecond)
		return "source of " + name, nil
	})
	if err := m.EvalModule(bg, "a.js", `export const x = await load('a'); globalThis.ranA = true`); err != nil {
		t.Fatal(err)
	}
	if err := m.EvalModule(bg, "b.js", `import { x } from "a.js"; globalThis.y = x + ', ' + await load('b')`); err != nil {
		t.Fatal(err)
	}
	if got, err := m.Eval(bg, `[ranA, y].join()`); err != nil || got != "true,source of a, source of b" {
		t.Fatalf("got %v, %v", got, err)
	}
	wantNoAsync(t, m)
}

// What a module throws, before or after an await, is the error.
func TestEvalModuleThrows(t *testing.T) {
	m := newTestVM(t)
	for _, src := range []string{
		`throw new RangeError('at once')`,
		`await null; throw new RangeError('after an await')`,
		`await Promise.reject(new RangeError('a rejection'))`,
	} {
		err := m.EvalModule(bg, "m.js", src)
		var e *Error
		if !errors.As(err, &e) || e.Name != "RangeError" {
			t.Errorf("%s: got %v, want the RangeError", src, err)
		}
	}
	if err := m.EvalModule(bg, "bad.js", `export const = 1`); err == nil || !strings.Contains(err.Error(), "SyntaxError") {
		t.Errorf("a syntax error: got %v", err)
	}
}

// A top-level await that nothing can settle is an error, once no job is left
// and no async Go function runs, which ErrNeverSettles matches: from
// EvalModule, from a module that imports that one, and from EvalBytecode of
// a module.
func TestEvalModuleNeverSettles(t *testing.T) {
	m := newTestVM(t)
	err := m.EvalModule(bg, "m.js", `await new Promise(() => {})`)
	if !errors.Is(err, errAwaitPending) || !errors.Is(err, ErrNeverSettles) {
		t.Fatalf("got %v, want the error of a top-level await still pending, which ErrNeverSettles matches", err)
	}
	err = m.EvalModule(bg, "n.js", `import "m.js"; globalThis.ranN = true`)
	if !errors.Is(err, ErrNeverSettles) {
		t.Fatalf("a module that imports it: got %v, want ErrNeverSettles", err)
	}
	code, err := m.CompileModule(bg, "", `await new Promise(() => {})`)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.EvalBytecode(bg, code); !errors.Is(err, ErrNeverSettles) {
		t.Fatalf("EvalBytecode of a module: got %v, want ErrNeverSettles", err)
	}
}

// A module name the engine would not show as it is runs nothing.
func TestEvalModuleName(t *testing.T) {
	m := newTestVM(t)
	err := m.EvalModule(bg, "a\nb.js", `globalThis.ran = true`)
	if err == nil || !strings.Contains(err.Error(), "not usable") {
		t.Fatalf("got %v, want the error of the name", err)
	}
	if got, err := m.Eval(bg, `typeof ran`); err != nil || got != "undefined" {
		t.Fatalf("got %v, %v: the module ran", got, err)
	}
}

// The end of ctx while the module waits for an async Go function is a stop:
// the call in flight is dropped, and the VM is good after it.
func TestEvalModuleCancel(t *testing.T) {
	m := newTestVM(t)
	release := make(chan struct{})
	mustAsync(t, m, "slow", func(ctx context.Context) (string, error) {
		<-release
		return "late", nil
	})
	waiting := awaitWaits(t)
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		<-waiting
		cancel()
	}()
	err := m.EvalModule(ctx, "m.js", `globalThis.got = await slow()`)
	wantCause(t, "EvalModule canceled while it waits", err, context.Canceled)
	close(release)
	waitDropped(t, m)
	if err := m.RunUntilIdle(bg); err != nil {
		t.Fatal(err)
	}
	if got, err := m.Eval(bg, `typeof got`); err != nil || got != "undefined" {
		t.Fatalf("got %v, %v", got, err)
	}
}

// Bytecode of a module waits for the async Go functions it awaits as
// EvalModule does.
func TestEvalBytecodeModuleWaitsForAsync(t *testing.T) {
	m := newTestVM(t)
	mustAsync(t, m, "load", func(ctx context.Context, name string) (string, error) {
		time.Sleep(5 * time.Millisecond)
		return "source of " + name, nil
	})
	code, err := m.CompileModule(bg, "", `globalThis.got = await load('a')`)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.EvalBytecode(bg, code); err != nil {
		t.Fatal(err)
	}
	if got, err := m.Eval(bg, `got`); err != nil || got != "source of a" {
		t.Fatalf("got %v, %v", got, err)
	}
}
