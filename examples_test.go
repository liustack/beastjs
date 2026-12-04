// Copyright (c) 2026 The liustack/beastjs Authors.
// SPDX-License-Identifier: MIT
// Use of this source code is governed by the MIT license in LICENSE at the
// root of this repository.

package beastjs_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/liustack/beastjs"
)

// newVM is NewVM for an example, which stops at an error.
func newVM() *beastjs.VM {
	m, err := beastjs.NewVM(nil)
	if err != nil {
		panic(err)
	}
	return m
}

// object is the result of an object literal, as the examples of Object use it.
func object() *beastjs.Object {
	m := newVM()
	defer m.Close()
	v, err := m.Eval(context.Background(), `({a: 42 + 314, b: 'foo'})`, beastjs.EvalGlobal)
	if err != nil {
		panic(err)
	}
	return v.(*beastjs.Object)
}

func ExampleObject_MarshalJSON() {
	b, err := object().MarshalJSON()
	if err != nil {
		panic(err)
	}
	fmt.Println(string(b))
	// Output:
	// {"a":356,"b":"foo"}
}

func ExampleObject_String() {
	fmt.Printf("%s\n", object())
	// Output:
	// {"a":356,"b":"foo"}
}

func ExampleObject_Into() {
	var s struct {
		A int    `json:"a"`
		B string `json:"b"`
	}
	if err := object().Into(&s); err != nil {
		panic(err)
	}
	fmt.Printf("%#v\n", s)
	// Output:
	// struct { A int "json:\"a\""; B string "json:\"b\"" }{A:356, B:"foo"}
}

func ExampleVM_Call_function() {
	m := newVM()
	defer m.Close()
	fmt.Println(m.Call(context.Background(), "parseInt", "1234"))
	// Output:
	// 1234 <nil>
}

func ExampleVM_Call_method() {
	m := newVM()
	defer m.Close()
	fmt.Println(m.Call(context.Background(), "Math.abs", -1234))
	// Output:
	// 1234 <nil>
}

func ExampleVM_Eval_exception() {
	m := newVM()
	defer m.Close()
	fmt.Println(m.Eval(context.Background(), `throw new Error('failed')`, beastjs.EvalGlobal))
	// Output:
	// <nil> Error: failed
}

func ExampleVM_Eval_expression() {
	m := newVM()
	defer m.Close()
	fmt.Println(m.Eval(context.Background(), `1 + 2`, beastjs.EvalGlobal))
	// Output:
	// 3 <nil>
}

func ExampleVM_Eval_object() {
	m := newVM()
	defer m.Close()
	fmt.Println(m.Eval(context.Background(), `({a: 42 + 314, b: 'foo'})`, beastjs.EvalGlobal))
	// Output:
	// {"a":356,"b":"foo"} <nil>
}

// A Go error a function returns is a string to javascript, not a throw.
func ExampleVM_RegisterFunc_error() {
	m := newVM()
	defer m.Close()
	if err := m.RegisterFunc("check", func(a int) error {
		if a < 0 {
			return errors.New("negative")
		}
		return nil
	}, false); err != nil {
		panic(err)
	}
	fmt.Println(m.Eval(context.Background(), `check(-1)`, beastjs.EvalGlobal))
	fmt.Println(m.Eval(context.Background(), `check(1)`, beastjs.EvalGlobal))
	// Output:
	// negative <nil>
	// <nil> <nil>
}

// Several results are an array.
func ExampleVM_RegisterFunc_multipleReturn() {
	m := newVM()
	defer m.Close()
	if err := m.RegisterFunc("scale", func(a, b int) (int, int) { return 10 * a, 100 * b }, false); err != nil {
		panic(err)
	}
	fmt.Println(m.Eval(context.Background(), `scale(2, 3)`, beastjs.EvalGlobal))
	// Output:
	// [20,300] <nil>
}

func ExampleVM_RegisterFunc_singleReturn() {
	m := newVM()
	defer m.Close()
	if err := m.RegisterFunc("madd", func(a, b, c int) int { return a + b*c }, false); err != nil {
		panic(err)
	}
	fmt.Println(m.Eval(context.Background(), `madd(2, 3, 5)`, beastjs.EvalGlobal))
	// Output:
	// 17 <nil>
}

// A function with no result returns undefined.
func ExampleVM_RegisterFunc_void() {
	m := newVM()
	defer m.Close()
	if err := m.RegisterFunc("show", func(a, b, c int) { fmt.Println(a + b*c) }, false); err != nil {
		panic(err)
	}
	fmt.Println(m.Eval(context.Background(), `show(2, 3, 5)`, beastjs.EvalGlobal))
	// Output:
	// 17
	// undefined <nil>
}

// Called on its own, a function that wants this gets undefined.
func ExampleVM_RegisterFunc_thisNull() {
	m := newVM()
	defer m.Close()
	if err := m.RegisterFunc("gofunc", func(this any) any { return this }, true); err != nil {
		panic(err)
	}
	fmt.Println(m.Eval(context.Background(), `gofunc()`, beastjs.EvalGlobal))
	// Output:
	// undefined <nil>
}

// Undefined in an array is null in its JSON.
func ExampleVM_RegisterFunc_thisNull2() {
	m := newVM()
	defer m.Close()
	if err := m.RegisterFunc("gofunc", func(this any, a int) (any, int) { return this, 10 * a }, true); err != nil {
		panic(err)
	}
	fmt.Println(m.Eval(context.Background(), `gofunc(42)`, beastjs.EvalGlobal))
	// Output:
	// [null,420] <nil>
}

// Called as a method, it gets the object, here as its JSON.
func ExampleVM_RegisterFunc_thisNonNull() {
	m := newVM()
	defer m.Close()
	if err := m.RegisterFunc("gofunc", func(this any) any { return this }, true); err != nil {
		panic(err)
	}
	fmt.Println(m.Eval(context.Background(), `({foo: 314, gofunc}).gofunc()`, beastjs.EvalGlobal))
	// Output:
	// {"foo":314} <nil>
}

func ExampleVM_RegisterFunc_thisNonNull2() {
	m := newVM()
	defer m.Close()
	if err := m.RegisterFunc("gofunc", func(this any, a int) (any, int) { return this, 10 * a }, true); err != nil {
		panic(err)
	}
	fmt.Println(m.Eval(context.Background(), `({foo: 314, gofunc}).gofunc(42)`, beastjs.EvalGlobal))
	// Output:
	// [{"foo":314},420] <nil>
}

// Each call has the whole timeout, and a loop that never ends stops when it
// runs out.
func ExampleOptions_timeout() {
	for _, d := range []time.Duration{100 * time.Millisecond, time.Second, 3 * time.Second} {
		m, err := beastjs.NewVM(&beastjs.Options{Timeout: d})
		if err != nil {
			panic(err)
		}
		start := time.Now()
		v, err := m.Eval(context.Background(), `for (;;) {}`, beastjs.EvalGlobal)
		took := time.Since(start)
		fmt.Println(v, err, d, took >= d/2 && took <= d*3/2)
		m.Close()
	}
	// Output:
	// <nil> InternalError: interrupted 100ms true
	// <nil> InternalError: interrupted 1s true
	// <nil> InternalError: interrupted 3s true
}

// The context of a call stops a script that would run for ever: another
// goroutine cancels it, or its deadline comes. The error tells which.
func ExampleVM_Eval_context() {
	m := newVM()
	defer m.Close()
	ctx, cancel := context.WithCancel(context.Background())
	start := time.Now()
	go func() {
		time.Sleep(time.Second)
		cancel()
	}()
	_, err := m.Eval(ctx, `for (;;) {}`, beastjs.EvalGlobal)
	fmt.Println(err, errors.Is(err, context.Canceled), time.Since(start).Truncate(200*time.Millisecond))

	ctx, cancel = context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	_, err = m.Eval(ctx, `for (;;) {}`, beastjs.EvalGlobal)
	fmt.Println(err, errors.Is(err, context.DeadlineExceeded))

	// A context that is done runs nothing.
	_, err = m.Eval(ctx, `globalThis.ran = true`, beastjs.EvalGlobal)
	ran, _ := m.Eval(context.Background(), `globalThis.ran`, beastjs.EvalGlobal)
	fmt.Println(err, ran)
	// Output:
	// InternalError: interrupted true 1s
	// InternalError: interrupted true
	// InternalError: interrupted undefined
}

// A Go function that blocks, such as a request to a server, runs on a
// goroutine of its own, and javascript gets a promise. Await runs the
// javascript and waits for the function on the goroutine that uses the VM.
func ExampleVM_RegisterAsyncFunc() {
	m := newVM()
	defer m.Close()
	if err := m.RegisterAsyncFunc("lookup", func(ctx context.Context, key string) (string, error) {
		// Here a program would ask a server, with ctx.
		return strings.ToUpper(key), nil
	}); err != nil {
		panic(err)
	}
	p, err := m.EvalValue(context.Background(), `(async () => (await lookup('a')) + (await lookup('b')))()`, beastjs.EvalGlobal)
	if err != nil {
		panic(err)
	}
	defer p.Free()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	v, err := m.Await(ctx, p)
	if err != nil {
		panic(err)
	}
	defer v.Free()
	fmt.Println(v.Any())
	// Output:
	// AB <nil>
}

// A pool of VMs collects between two renders, as tifa's pool does: a young
// collection after each render, and a full one when the young one leaves
// 1.5 times what the VM kept after its last full one, every 256 renders, or
// when the engine collected by itself during the render. The full one gives
// the free memory back, and a pool gives it back once more when a VM has
// been idle for a second. The GC threshold of the next render is twice what
// the VM keeps, or what a render needs when that is more, at most half way
// from it to the memory limit. GC runs the callbacks of FinalizationRegistry
// too, under a context of its own.
func ExampleVM_GC() {
	const limit, need = 64 << 20, 4 << 20
	m, err := beastjs.NewVM(&beastjs.Options{MemoryLimit: limit})
	if err != nil {
		panic(err)
	}
	defer m.Close()
	threshold := func(live uintptr) uintptr { return min(max(2*live, need), live/2+limit/2) }
	collect := func(kind beastjs.GCKind) {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		if err := m.GC(ctx, kind); err != nil {
			// A callback threw or did not end: a pool closes the VM.
			panic(err)
		}
	}
	collect(beastjs.FullGC)
	live := m.MemorySize()
	m.SetGCThreshold(threshold(live))
	young, fulls := 0, 0
	for range 1000 {
		set := m.GCThreshold()
		if _, err := m.Eval(context.Background(), `JSON.stringify(Array.from({length: 1000}, (_, i) => ({i})))`, beastjs.EvalGlobal); err != nil {
			panic(err)
		}
		// The threshold moved: the engine ran a full collection by itself.
		full := m.GCThreshold() != set
		if !full && young < 256 {
			collect(beastjs.YoungGC)
			young++
			if m.MemorySize() < live+live/2 {
				continue
			}
		}
		collect(beastjs.FullGC)
		young, live = 0, m.MemorySize()
		fulls++
		m.SetGCThreshold(threshold(live))
		if _, err := m.ReleaseMemory(); err != nil {
			panic(err)
		}
	}
	fmt.Println(fulls > 0 && fulls < 1000)
	// Output: true
}
