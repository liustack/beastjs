// Copyright (c) 2026 The liustack/beastjs Authors.
// SPDX-License-Identifier: MIT
// Use of this source code is governed by the MIT license in LICENSE at the
// root of this repository.

package beastjs // import "github.com/liustack/beastjs"

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/liustack/beastjs/internal/cengine"
)

// The async Go functions of RegisterAsyncFunc and Await. Run them with -race
// too: the functions run on goroutines of their own.

// mustAsync registers f as an async function or fails the test.
func mustAsync(t *testing.T, m *VM, name string, f any) {
	t.Helper()
	if err := m.RegisterAsyncFunc(name, f); err != nil {
		t.Fatalf("RegisterAsyncFunc(%q): %v", name, err)
	}
}

// awaitJS evaluates js and awaits its value with ctx.
func awaitJS(t *testing.T, m *VM, ctx context.Context, js string) (any, error) {
	t.Helper()
	p, err := m.EvalValue(bg, js, EvalGlobal)
	if err != nil {
		t.Fatalf("%s: %v", js, err)
	}
	defer p.Free()
	return awaitAny(m, ctx, p)
}

// awaitAny awaits p and returns its value as a Go value.
func awaitAny(m *VM, ctx context.Context, p Value) (any, error) {
	v, err := m.Await(ctx, p)
	if err != nil {
		return nil, err
	}
	defer v.Free()
	return v.Any()
}

// awaitWaits makes each Await of the test send a token on the channel it
// returns as it is about to wait, once it is a call into the VM.
func awaitWaits(t *testing.T) <-chan struct{} {
	ch := make(chan struct{}, 1)
	awaitWaitHook = func() {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
	t.Cleanup(func() { awaitWaitHook = nil })
	return ch
}

func TestAsyncFuncResolves(t *testing.T) {
	m := newTestVM(t)
	mustAsync(t, m, "double", func(ctx context.Context, n int) (int, error) {
		time.Sleep(time.Millisecond)
		return 2 * n, nil
	})
	got, err := awaitJS(t, m, context.Background(), `double(21)`)
	if err != nil || got != 42 {
		t.Fatalf("got %v, %v, want 42", got, err)
	}
	got, err = awaitJS(t, m, context.Background(), `(async () => {
		const [a, b] = await Promise.all([double(1), double(2)])
		return a + b + await double(10)
	})()`)
	if err != nil || got != 26 {
		t.Fatalf("got %v, %v, want 26", got, err)
	}
}

func TestAsyncFuncArgsAndResults(t *testing.T) {
	m := newTestVM(t)
	mustAsync(t, m, "echo", func(ctx context.Context, s string, n float64, o *Object, rest ...any) (map[string]any, error) {
		return map[string]any{"s": s, "n": n, "o": o, "rest": rest}, nil
	})
	mustAsync(t, m, "none", func(ctx context.Context) error { return nil })
	got, err := awaitJS(t, m, context.Background(), `echo('a', 1.5, {x: [1]}, true, null).then(JSON.stringify)`)
	if want := `{"n":1.5,"o":{"x":[1]},"rest":[true,null],"s":"a"}`; err != nil || got != want {
		t.Fatalf("got %v, %v, want %s", got, err, want)
	}
	got, err = awaitJS(t, m, context.Background(), `none().then(v => v === undefined)`)
	if err != nil || got != true {
		t.Fatalf("got %v, %v, want true", got, err)
	}
	// The function's length counts the parameters after ctx.
	if got, err := m.Eval(bg, `[echo.length, none.length, typeof echo]`, EvalGlobal); err != nil || got.(*Object).String() != `[3,0,"function"]` {
		t.Fatalf("got %v, %v", got, err)
	}
}

// What goes wrong in a call is a rejection, as WebIDL makes it for a function
// that returns a promise: the call itself throws nothing.
func TestAsyncFuncCallRejects(t *testing.T) {
	m := newTestVM(t)
	mustAsync(t, m, "one", func(ctx context.Context, n int) (int, error) { return n, nil })
	for _, js := range []string{`one()`, `one(1, 2)`, `one('x')`, `one(null)`} {
		p, err := m.EvalValue(bg, js, EvalGlobal)
		if err != nil {
			t.Fatalf("%s threw %v, want a rejected promise", js, err)
		}
		_, err = m.Await(context.Background(), p)
		p.Free()
		var e *Error
		if !errors.As(err, &e) || e.Name != "TypeError" || e.uncatchable {
			t.Fatalf("%s: got %v, want a TypeError", js, err)
		}
	}
}

func TestAsyncFuncError(t *testing.T) {
	m := newTestVM(t)
	mustAsync(t, m, "fail", func(ctx context.Context, msg string) (string, error) {
		if msg == "range" {
			return "", &Error{Name: "RangeError", Message: "out of range"}
		}
		return "ignored", errors.New(msg)
	})
	_, err := awaitJS(t, m, context.Background(), `fail('no such module')`)
	wantError(t, err, "TypeError", "no such module")
	wantKind(t, err, thrown)
	_, err = awaitJS(t, m, context.Background(), `fail('range')`)
	wantError(t, err, "RangeError", "out of range")
	got, err := awaitJS(t, m, context.Background(), `(async () => {
		try { await fail('caught') } catch (e) { return e instanceof TypeError && e.message }
	})()`)
	if err != nil || got != "caught" {
		t.Fatalf("got %v, %v, want caught", got, err)
	}
}

func TestRegisterAsyncFuncRefuses(t *testing.T) {
	m := newTestVM(t)
	if err := m.RegisterFunc("taken", func() {}, false); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name string
		f    any
		want string
	}{
		{"nil", nil, "not a function"},
		{"notFunc", 1, "not a function"},
		{"noCtx", func(s string) (string, error) { return s, nil }, "context.Context"},
		{"noArgs", func() error { return nil }, "context.Context"},
		{"noError", func(ctx context.Context) string { return "" }, "error"},
		{"noResults", func(ctx context.Context) {}, "error"},
		{"threeResults", func(ctx context.Context) (int, int, error) { return 0, 0, nil }, "error"},
		{"errorFirst", func(ctx context.Context) (error, int) { return nil, 0 }, "error"},
		{"valueParam", func(ctx context.Context, v Value) error { return nil }, "Value"},
		{"valueResult", func(ctx context.Context) (Value, error) { return Value{}, nil }, "Value"},
		{"taken", func(ctx context.Context) error { return nil }, "already registered"},
		{"", func(ctx context.Context) error { return nil }, "empty"},
	}
	for _, c := range cases {
		err := m.RegisterAsyncFunc(c.name, c.f)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("RegisterAsyncFunc(%q): got %v, want an error with %q", c.name, err, c.want)
		}
	}
	mustAsync(t, m, "twice", func(ctx context.Context) error { return nil })
	if err := m.RegisterAsyncFunc("twice", func(ctx context.Context) error { return nil }); err == nil {
		t.Error("registered twice")
	}
}

func TestAwaitPlainPromises(t *testing.T) {
	m := newTestVM(t)
	ctx := context.Background()
	got, err := awaitJS(t, m, ctx, `Promise.resolve(1).then(v => v + 1)`)
	if err != nil || got != 2 {
		t.Fatalf("got %v, %v, want 2", got, err)
	}
	// Not a promise: the value itself.
	got, err = awaitJS(t, m, ctx, `'plain'`)
	if err != nil || got != "plain" {
		t.Fatalf("got %v, %v, want plain", got, err)
	}
	v, err := m.Await(ctx, UndefinedValue)
	if err != nil || !v.IsUndefined() {
		t.Fatalf("got %v, %v, want undefined", v, err)
	}
	// A rejection is the error, as Eval gives it.
	_, err = awaitJS(t, m, ctx, `Promise.reject(new RangeError('no'))`)
	wantError(t, err, "RangeError", "no")
	// v stays the caller's: awaited twice, freed once.
	p, err := m.EvalValue(bg, `Promise.resolve('again')`, EvalGlobal)
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if got, err := awaitAny(m, ctx, p); err != nil || got != "again" {
			t.Fatalf("got %v, %v, want again", got, err)
		}
	}
	p.Free()
}

// A promise nothing can settle is an error at once, not a hang.
func TestAwaitNeverSettles(t *testing.T) {
	m := newTestVM(t)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	for _, js := range []string{
		`new Promise(() => {})`,
		`Promise.resolve().then(() => new Promise(() => {}))`,
	} {
		_, err := awaitJS(t, m, ctx, js)
		if !errors.Is(err, ErrNeverSettles) {
			t.Fatalf("%s: got %v, want %v", js, err, ErrNeverSettles)
		}
	}
	if ctx.Err() != nil {
		t.Fatal("Await waited for the context")
	}
}

func TestAwaitOtherVM(t *testing.T) {
	m, other := newTestVM(t), newTestVM(t)
	p, err := other.EvalValue(bg, `Promise.resolve(1)`, EvalGlobal)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Free()
	if _, err := m.Await(context.Background(), p); !errors.Is(err, errForeignValue) {
		t.Fatalf("got %v, want %v", err, errForeignValue)
	}
}

// Await inside a call into the VM, from a Go function javascript called,
// would wait with javascript stopped halfway: it is an error.
func TestAwaitInsideCall(t *testing.T) {
	m := newTestVM(t)
	var got, plain error
	if err := m.RegisterFunc("inner", func(p Value) {
		_, got = m.Await(context.Background(), p)
		// A value that is no promise is refused too.
		_, plain = m.Await(context.Background(), UndefinedValue)
	}, false); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Eval(bg, `inner(Promise.resolve(1))`, EvalGlobal); err != nil {
		t.Fatal(err)
	}
	if !errors.Is(got, errAwaitInCall) || !errors.Is(plain, errAwaitInCall) {
		t.Fatalf("got %v and %v, want %v", got, plain, errAwaitInCall)
	}
}

// Await of a closed VM returns ErrClosed as every call of one does, whatever
// v is.
func TestAwaitClosed(t *testing.T) {
	m, err := NewVM(nil)
	if err != nil {
		t.Fatal(err)
	}
	m.Close()
	if _, err := m.Await(context.Background(), UndefinedValue); !errors.Is(err, ErrClosed) {
		t.Fatalf("Await of a closed VM: %v, want ErrClosed", err)
	}
}

// The end of the context of Await is a stop: it ends the wait, with an error
// that matches ctx.Err(), and drops the call in flight.
func TestAwaitContext(t *testing.T) {
	m := newTestVM(t)
	release := make(chan struct{})
	mustAsync(t, m, "slow", func(ctx context.Context) (string, error) {
		<-release
		return "late", nil
	})
	p, err := m.EvalValue(bg, `slow()`, EvalGlobal)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Free()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	_, err = m.Await(ctx, p)
	wantCause(t, "Await past its deadline", err, context.DeadlineExceeded)
	// The VM is good, and the end of ctx was a stop, which dropped the call.
	if got, err := m.Eval(bg, `1 + 1`, EvalGlobal); err != nil || got != 2 {
		t.Fatalf("got %v, %v", got, err)
	}
	close(release)
	if _, err := awaitAny(m, context.Background(), p); !errors.Is(err, ErrNeverSettles) {
		t.Fatalf("got %v, want %v", err, ErrNeverSettles)
	}
	waitDropped(t, m)
}

// The eval timeout counts the time javascript runs inside Await, not the
// time it waits for an async function.
func TestAwaitTimeout(t *testing.T) {
	m := newTestVM(t)
	mustAsync(t, m, "sleep", func(ctx context.Context, ms int) (int, error) {
		time.Sleep(time.Duration(ms) * time.Millisecond)
		return ms, nil
	})
	m.setEvalTimeout(100 * time.Millisecond)
	// 60 ms of javascript, spread over 360 ms, polls past the deadline when
	// the wait counts.
	got, err := awaitJS(t, m, context.Background(), `(async () => {
		const busy = ms => { const t = Date.now(); while (Date.now() - t < ms); }
		let s = 0
		for (let i = 0; i < 2; i++) { s += await sleep(150); busy(30) }
		return s
	})()`)
	if err != nil || got != 300 {
		t.Fatalf("got %v, %v, want 300", got, err)
	}
	start := time.Now()
	_, err = awaitJS(t, m, context.Background(), `sleep(150).then(() => { for (;;); })`)
	wantKind(t, err, interrupted)
	if d := time.Since(start); d > 5*time.Second {
		t.Fatalf("the timeout stopped the loop after %v", d)
	}
	if got, err := m.Eval(bg, `1 + 1`, EvalGlobal); err != nil || got != 2 {
		t.Fatalf("got %v, %v", got, err)
	}
}

// Interrupt ends an Await that waits, with the error of an interrupted
// script, and the VM stays good. The stop drops the call it waited for.
func TestAwaitInterrupt(t *testing.T) {
	m := newTestVM(t)
	release := make(chan struct{})
	mustAsync(t, m, "slow", func(ctx context.Context) (int, error) {
		<-release
		return 7, nil
	})
	p, err := m.EvalValue(bg, `slow()`, EvalGlobal)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Free()
	waiting := awaitWaits(t)
	go func() {
		<-waiting
		m.interrupt()
	}()
	_, err = m.Await(context.Background(), p)
	wantKind(t, err, interrupted)
	if got, err := m.Eval(bg, `1 + 1`, EvalGlobal); err != nil || got != 2 {
		t.Fatalf("got %v, %v", got, err)
	}
	close(release)
	if _, err := awaitAny(m, context.Background(), p); !errors.Is(err, ErrNeverSettles) {
		t.Fatalf("got %v, want %v", err, ErrNeverSettles)
	}
	waitDropped(t, m)
}

// waitDropped waits until the async calls a stop dropped have returned, and
// checks that the next call into the VM gave back their places and bytes.
func waitDropped(t *testing.T, m *VM) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		if _, err := m.Eval(bg, `0`, EvalGlobal); err != nil {
			t.Fatal(err)
		}
		if m.asyncDropped == 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("%d dropped calls still running", m.asyncDropped)
		}
		time.Sleep(time.Millisecond)
	}
	wantNoAsync(t, m)
}

// A panic of the Go function rejects its promise and goes on from the Await
// that applies it, as the panic of a RegisterFunc function goes on from the
// call into javascript.
func TestAsyncFuncPanics(t *testing.T) {
	m := newTestVM(t)
	mustAsync(t, m, "boom", func(ctx context.Context) (int, error) { panic("boom") })
	p, err := m.EvalValue(bg, `globalThis.p = boom(); p`, EvalGlobal)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Free()
	func() {
		defer func() {
			if r := recover(); r != "boom" {
				t.Fatalf("Await panicked with %v, want boom", r)
			}
		}()
		m.Await(context.Background(), p)
		t.Fatal("Await did not panic")
	}()
	got, err := awaitJS(t, m, context.Background(), `p.catch(e => e.name + ': ' + e.message)`)
	if want := "InternalError: panic in Go function boom: boom"; err != nil || got != want {
		t.Fatalf("got %v, %v, want %s", got, err, want)
	}
}

func TestAsyncFuncGoexit(t *testing.T) {
	m := newTestVM(t)
	mustAsync(t, m, "quit", func(ctx context.Context) error {
		runtime.Goexit()
		return nil
	})
	_, err := awaitJS(t, m, context.Background(), `quit()`)
	wantError(t, err, "InternalError", "Go function quit called runtime.Goexit")
}

// A Go function that uses the VM while Await waits is caught as a call of
// another goroutine: the Await panics with that message.
func TestAsyncFuncUsesVM(t *testing.T) {
	m := newTestVM(t)
	waiting := awaitWaits(t)
	mustAsync(t, m, "bad", func(ctx context.Context) error {
		<-waiting
		_, err := m.Eval(bg, `1`, EvalGlobal)
		return err
	})
	p, err := m.EvalValue(bg, `bad()`, EvalGlobal)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Free()
	func() {
		defer func() {
			if r := recover(); r != concurrentPanic {
				t.Fatalf("Await panicked with %v, want %q", r, concurrentPanic)
			}
		}()
		m.Await(context.Background(), p)
	}()
	if got, err := m.Eval(bg, `1 + 1`, EvalGlobal); err != nil || got != 2 {
		t.Fatalf("got %v, %v", got, err)
	}
}

// Only Await applies the results: Eval, Call and ExecutePendingJobs leave a
// finished call pending.
func TestOnlyAwaitApplies(t *testing.T) {
	m := newTestVM(t)
	done := make(chan struct{})
	mustAsync(t, m, "quick", func(ctx context.Context) (int, error) {
		defer close(done)
		return 1, nil
	})
	if _, err := m.Eval(bg, `globalThis.got = 0; globalThis.p = quick().then(v => got = v)`, EvalGlobal); err != nil {
		t.Fatal(err)
	}
	<-done
	if _, err := m.ExecutePendingJobs(bg); err != nil {
		t.Fatal(err)
	}
	if got, _ := m.Eval(bg, `got`, EvalGlobal); got != 0 {
		t.Fatalf("got %v before Await, want 0", got)
	}
	if got, err := awaitJS(t, m, context.Background(), `p`); err != nil || got != 1 {
		t.Fatalf("got %v, %v, want 1", got, err)
	}
}

func TestAsyncModule(t *testing.T) {
	m := newTestVM(t)
	mustAsync(t, m, "load", func(ctx context.Context, name string) (string, error) { return "source of " + name, nil })
	p, err := m.EvalValue(bg, `globalThis.got = await load('a') + ', ' + await load('b')`, EvalModule)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Free()
	if _, err := awaitAny(m, context.Background(), p); err != nil {
		t.Fatal(err)
	}
	if got, err := m.Eval(bg, `got`, EvalGlobal); err != nil || got != "source of a, source of b" {
		t.Fatalf("got %v, %v", got, err)
	}
}

// At most maxAsyncCalls calls run at once in a VM: the next is rejected.
func TestAsyncCallsBound(t *testing.T) {
	m := newTestVM(t)
	release := make(chan struct{})
	mustAsync(t, m, "block", func(ctx context.Context) error {
		<-release
		return nil
	})
	if _, err := m.Eval(bg, fmt.Sprintf(`globalThis.ps = []; for (let i = 0; i < %d; i++) ps.push(block())`, maxAsyncCalls+1), EvalGlobal); err != nil {
		t.Fatal(err)
	}
	_, err := awaitJS(t, m, context.Background(), `ps.pop()`)
	var e *Error
	if !errors.As(err, &e) || e.Name != "RangeError" || !strings.Contains(e.Message, fmt.Sprint(maxAsyncCalls)) {
		t.Fatalf("got %v, want a RangeError that names %d", err, maxAsyncCalls)
	}
	close(release)
	if got, err := awaitJS(t, m, context.Background(), `Promise.all(ps).then(a => a.length)`); err != nil || got != maxAsyncCalls {
		t.Fatalf("got %v, %v", got, err)
	}
}

// The arguments the calls in flight hold in Go count against the room under
// the memory limit: past it the call runs out of memory, and the stop gives
// them back once they return.
func TestAsyncArgsRoom(t *testing.T) {
	m := newTestVM(t)
	m.setMemoryLimit(32 << 20)
	release := make(chan struct{})
	var calls atomic.Int32
	mustAsync(t, m, "keep", func(ctx context.Context, s string) (int, error) {
		if len(s) == 4<<20 {
			calls.Add(1)
		}
		<-release
		return len(s), nil
	})
	_, err := m.Eval(bg, `globalThis.ps = []; const s = 'x'.repeat(4 << 20); for (let i = 0; i < 64; i++) ps.push(keep(s))`, EvalGlobal)
	wantKind(t, err, outOfMemory)
	close(release)
	waitDropped(t, m)
	if n := calls.Load(); n == 0 || n >= 16 {
		t.Fatalf("%d calls got their argument before the limit", n)
	}
}

// A result is made under the memory limit: one that does not fit ends the
// Await, and the VM stays good.
func TestAsyncResultMemoryLimit(t *testing.T) {
	m := newTestVM(t)
	m.setMemoryLimit(16 << 20)
	mustAsync(t, m, "big", func(ctx context.Context) (string, error) {
		return strings.Repeat("x", 64<<20), nil
	})
	_, err := awaitJS(t, m, context.Background(), `big()`)
	wantKind(t, err, outOfMemory)
	if got, err := m.Eval(bg, `1 + 1`, EvalGlobal); err != nil || got != 2 {
		t.Fatalf("got %v, %v", got, err)
	}
}

// Close cancels the context of the calls in flight, and their results are
// dropped.
func TestAsyncClose(t *testing.T) {
	m, err := NewVM(nil)
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	var canceled atomic.Int32
	const n = 50
	wg.Add(n)
	mustAsync(t, m, "wait", func(ctx context.Context, i int) (int, error) {
		defer wg.Done()
		if i%2 == 0 {
			// Some finish around Close.
			return i, nil
		}
		<-ctx.Done()
		canceled.Add(1)
		return i, ctx.Err()
	})
	if _, err := m.Eval(bg, fmt.Sprintf(`for (let i = 0; i < %d; i++) wait(i)`, n), EvalGlobal); err != nil {
		t.Fatal(err)
	}
	if err := m.Close(); err != nil {
		t.Fatal(err)
	}
	wg.Wait()
	if got := canceled.Load(); got != n/2 {
		t.Fatalf("%d calls saw the context canceled, want %d", got, n/2)
	}
}

// A pool passes a VM from goroutine to goroutine: the calls one started
// finish while another runs calls in the VM, and an Await of a third applies
// them.
func TestAsyncHandOver(t *testing.T) {
	m := newTestVM(t)
	mustAsync(t, m, "work", func(ctx context.Context, i int) (int, error) {
		time.Sleep(time.Duration(i%5) * time.Millisecond)
		return i * i, nil
	})
	pool := make(chan *VM, 1)
	var p Value
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		var err error
		p, err = m.EvalValue(bg, `Promise.all(Array.from({length: 100}, (_, i) => work(i))).then(a => a.reduce((s, x) => s + x, 0))`, EvalGlobal)
		if err != nil {
			t.Error(err)
		}
		pool <- m
	}()
	wg.Add(1)
	go func() {
		defer wg.Done()
		vm := <-pool
		// Calls of this goroutine while the results come in.
		for range 20 {
			if _, err := vm.Eval(bg, `(() => { let s = 0; for (let i = 0; i < 1e4; i++) s += i; return s })()`, EvalGlobal); err != nil {
				t.Error(err)
			}
		}
		pool <- vm
	}()
	wg.Wait()
	done := make(chan struct{})
	go func() {
		defer close(done)
		vm := <-pool
		got, err := awaitAny(vm, context.Background(), p)
		if want := 328350; err != nil || got != want {
			t.Errorf("got %v, %v, want %d", got, err, want)
		}
		p.Free()
	}()
	<-done
}

// Many VMs, each with its calls, on goroutines at once.
func TestAsyncConcurrentVMs(t *testing.T) {
	var wg sync.WaitGroup
	for g := range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			m, err := NewVM(nil)
			if err != nil {
				t.Error(err)
				return
			}
			defer m.Close()
			if err := m.RegisterAsyncFunc("add", func(ctx context.Context, a, b int) (int, error) { return a + b, nil }); err != nil {
				t.Error(err)
				return
			}
			p, err := m.EvalValue(bg, fmt.Sprintf(`(async () => { let s = 0; for (let i = 0; i < 200; i++) s = await add(s, %d); return s })()`, g), EvalGlobal)
			if err != nil {
				t.Error(err)
				return
			}
			defer p.Free()
			if got, err := awaitAny(m, context.Background(), p); err != nil || got != 200*g {
				t.Errorf("got %v, %v, want %d", got, err, 200*g)
			}
		}()
	}
	wg.Wait()
}

// wantNoAsync checks that m holds no call and charges no byte once every call
// was applied.
func wantNoAsync(t *testing.T, m *VM) {
	t.Helper()
	defer m.unclaim(m.hold())
	if m.asyncCalls != 0 || m.asyncBytes != 0 || m.asyncHead != nil {
		t.Fatalf("%d calls, %d bytes left in flight", m.asyncCalls, m.asyncBytes)
	}
}

// Each argument is charged against the room as it converts: copies of one
// long string stop at the limit, not after every copy was made in Go.
func TestAsyncArgsChargedOneByOne(t *testing.T) {
	m := newTestVM(t)
	m.setMemoryLimit(32 << 20)
	release := make(chan struct{})
	mustAsync(t, m, "keep", func(ctx context.Context, s ...string) (int, error) {
		<-release
		return len(s), nil
	})
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	_, err := m.Eval(bg, `globalThis.p = keep(...Array(100).fill('x'.repeat(4 << 20)))`, EvalGlobal)
	runtime.ReadMemStats(&after)
	wantKind(t, err, outOfMemory)
	if got := after.TotalAlloc - before.TotalAlloc; got > 96<<20 {
		t.Fatalf("the call allocated %d MiB in Go before it ran out of memory", got>>20)
	}
	close(release)
	wantNoAsync(t, m)
}

// Arguments of any type are charged, the many of a variadic call too.
func TestAsyncScalarArgsCharged(t *testing.T) {
	m := newTestVM(t)
	m.setMemoryLimit(32 << 20)
	release := make(chan struct{})
	var calls atomic.Int32
	mustAsync(t, m, "sum", func(ctx context.Context, n ...int) (int, error) {
		if len(n) == 20000 {
			calls.Add(1)
		}
		<-release
		return len(n), nil
	})
	_, err := m.Eval(bg, `globalThis.ps = []; const a = Array(20000).fill(1); for (let i = 0; i < 1000; i++) ps.push(sum(...a))`, EvalGlobal)
	wantKind(t, err, outOfMemory)
	close(release)
	waitDropped(t, m)
	if n := calls.Load(); n == 0 || n >= 200 {
		t.Fatalf("%d calls got their arguments before the limit", n)
	}
}

// A call whose argument starts another call as it converts takes its place
// first: the calls in flight stay at maxAsyncCalls.
func TestAsyncCallsBoundReentrant(t *testing.T) {
	m := newTestVM(t)
	release := make(chan struct{})
	mustAsync(t, m, "block", func(ctx context.Context, x any) error {
		<-release
		return nil
	})
	_, err := m.Eval(bg, fmt.Sprintf(`
		globalThis.ps = []
		for (let i = 0; i < %d; i++) ps.push(block(i))
		globalThis.outer = block({ toJSON() { globalThis.inner = block(0); return 1 } })`, maxAsyncCalls-1), EvalGlobal)
	if err != nil {
		t.Fatal(err)
	}
	if n := m.asyncCalls; n != maxAsyncCalls {
		t.Fatalf("%d calls in flight, want %d", n, maxAsyncCalls)
	}
	_, err = awaitJS(t, m, context.Background(), `inner`)
	if e := (*Error)(nil); !errors.As(err, &e) || e.Name != "RangeError" {
		t.Fatalf("got %v, want a RangeError", err)
	}
	close(release)
	if _, err := awaitJS(t, m, context.Background(), `Promise.all([...ps, outer])`); err != nil {
		t.Fatal(err)
	}
	wantNoAsync(t, m)
}

// The bytes the arguments of calls in flight hold in Go are taken from the
// room the engine has under the memory limit, until the call is applied.
func TestAsyncArgsHeldFromEngine(t *testing.T) {
	m := newTestVM(t)
	m.setMemoryLimit(32 << 20)
	release := make(chan struct{})
	mustAsync(t, m, "keep", func(ctx context.Context, s string) (int, error) {
		<-release
		return len(s), nil
	})
	if _, err := m.Eval(bg, `globalThis.p = keep('x'.repeat(12 << 20))`, EvalGlobal); err != nil {
		t.Fatal(err)
	}
	const grow = `'y'.repeat(22 << 20).length`
	_, err := m.Eval(bg, grow, EvalGlobal)
	wantKind(t, err, outOfMemory)
	close(release)
	if _, err := awaitJS(t, m, context.Background(), `p`); !errors.Is(err, ErrNeverSettles) {
		t.Fatalf("got %v, want %v", err, ErrNeverSettles)
	}
	waitDropped(t, m)
	if got, err := m.Eval(bg, grow, EvalGlobal); err != nil || got != 22<<20 {
		t.Fatalf("after the call: got %v, %v", got, err)
	}
}

// Close frees the promises of the calls not applied, finished or still
// running: the runtime is freed whole.
func TestAsyncCloseLeaksNothing(t *testing.T) {
	m, err := NewVM(nil)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	release := make(chan struct{})
	defer close(release)
	mustAsync(t, m, "quick", func(ctx context.Context) (int, error) {
		defer close(done)
		return 1, nil
	})
	mustAsync(t, m, "slow", func(ctx context.Context) (int, error) {
		<-release
		return 2, nil
	})
	if _, err := m.Eval(bg, `quick(); slow(); undefined`, EvalGlobal); err != nil {
		t.Fatal(err)
	}
	<-done
	leaked := cengine.Leaked()
	if err := m.Close(); err != nil {
		t.Fatal(err)
	}
	if n := cengine.Leaked() - leaked; n != 0 {
		t.Fatalf("Close left %d blocks in use", n)
	}
}
