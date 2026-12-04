// Copyright (c) 2026 The liustack/beastjs Authors.
// SPDX-License-Identifier: MIT
// Use of this source code is governed by the MIT license in LICENSE at the
// root of this repository.

package beastjs // import "github.com/liustack/beastjs"

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"
)

// panicOf runs f and returns what it panicked with, nil when it returned.
func panicOf(f func()) (p any) {
	defer func() { p = recover() }()
	f()
	return nil
}

// busyVM starts a call on another goroutine that runs javascript until
// Interrupt, and returns once the call runs. The call's error comes on the
// channel.
func busyVM(t *testing.T, m *VM) <-chan error {
	t.Helper()
	if err := m.setEvalTimeout(time.Minute); err != nil {
		t.Fatal(err)
	}
	started := make(chan struct{})
	var once sync.Once
	if err := m.RegisterFunc("started", func() { once.Do(func() { close(started) }) }, false); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := m.Eval(bg, `started(); for (;;) {}`, EvalGlobal)
		done <- err
	}()
	<-started
	// started returned: m is busy, not lent to it. A call made while it is
	// lent would run as a call of the Go function (claim).
	waitUse(m, useBusy)
	return done
}

// waitUse waits until m is in state s.
func waitUse(m *VM, s int32) {
	for m.use.Load() != s {
		time.Sleep(100 * time.Microsecond)
	}
}

// stopBusy interrupts the call of busyVM and checks that it ended as an
// interrupted call ends: the panic of the other goroutine left it alone.
func stopBusy(t *testing.T, m *VM, done <-chan error) {
	t.Helper()
	m.interrupt()
	var e *Error
	if err := <-done; !errors.As(err, &e) || !e.interrupted {
		t.Fatalf("the busy call: %v, want an interrupted error", err)
	}
	if v, err := m.Eval(bg, `6 * 7`, EvalGlobal); err != nil || v != 42 {
		t.Fatalf("Eval after the panic: %v, %v, want 42", v, err)
	}
}

// A call that starts while another goroutine runs one in the VM panics with
// the message that says so, and leaves the running call and the VM as they
// were: each exported method that reads or changes the VM.
func TestConcurrentCallPanics(t *testing.T) {
	for _, c := range []struct {
		name string
		call func(m *VM, v Value)
	}{
		{"Eval", func(m *VM, v Value) { m.Eval(bg, `1`, EvalGlobal) }},
		{"Call", func(m *VM, v Value) { m.Call(bg, `Math.max`, 1, 2) }},
		{"Compile", func(m *VM, v Value) { m.Compile(bg, `1`, EvalGlobal) }},
		{"ExecutePendingJobs", func(m *VM, v Value) { m.ExecutePendingJobs(bg) }},
		{"Close", func(m *VM, v Value) { m.Close() }},
		{"Value.Free", func(m *VM, v Value) { v.Free() }},
		{"Value.Dup", func(m *VM, v Value) { v.Dup() }},
		{"Value.Property", func(m *VM, v Value) { v.Property(atomName) }},
		{"GC FullGC", func(m *VM, v Value) { m.GC(bg, FullGC) }},
		{"GC YoungGC", func(m *VM, v Value) { m.GC(bg, YoungGC) }},
		{"SetEvalTimeout", func(m *VM, v Value) { m.setEvalTimeout(0) }},
		{"SetMemoryLimit", func(m *VM, v Value) { m.setMemoryLimit(^uintptr(0)) }},
		{"SetGCThreshold", func(m *VM, v Value) { m.SetGCThreshold(1 << 20) }},
		{"GCThreshold", func(m *VM, v Value) { m.GCThreshold() }},
		{"MemorySize", func(m *VM, v Value) { m.MemorySize() }},
		{"MemoryFree", func(m *VM, v Value) { m.MemoryFree() }},
		{"MemoryUsage", func(m *VM, v Value) { m.MemoryUsage() }},
		{"SetMaxStackSize", func(m *VM, v Value) { m.setMaxStackSize(100) }},
		{"SetStrip", func(m *VM, v Value) { m.setStrip(StripDebug) }},
		{"SetClock", func(m *VM, v Value) { m.SetClock(time.Now) }},
		{"Now", func(m *VM, v Value) { m.Now() }},
		{"OnClose", func(m *VM, v Value) { m.OnClose(func() {}) }},
		{"NewString", func(m *VM, v Value) { m.NewString("x") }},
		{"NewAtom", func(m *VM, v Value) { m.NewAtom("x") }},
		{"NewObjectValue", func(m *VM, v Value) { m.NewObjectValue() }},
		{"GlobalObject", func(m *VM, v Value) { m.GlobalObject() }},
		{"RegisterFunc", func(m *VM, v Value) { m.RegisterFunc("f", func() {}, false) }},
		{"TrackRejections", func(m *VM, v Value) { m.trackRejections(1) }},
		{"UnhandledRejections", func(m *VM, v Value) { m.UnhandledRejections() }},
	} {
		t.Run(c.name, func(t *testing.T) {
			m := newTestVM(t)
			v, err := m.EvalValue(bg, `({})`, EvalGlobal)
			if err != nil {
				t.Fatal(err)
			}
			defer v.Free()
			done := busyVM(t, m)
			p := panicOf(func() { c.call(m, v) })
			if s, _ := p.(string); !strings.Contains(s, "two goroutines used one VM at the same time") {
				t.Errorf("panic %v, want the one of two goroutines", p)
			}
			stopBusy(t, m, done)
		})
	}
}

// A Go function that javascript called calls the VM again on its own
// goroutine, as deep as it likes: RegisterFunc, RegisterHostFunc and a
// Builtin.
func TestNestedCallsSameGoroutine(t *testing.T) {
	m := newTestVM(t)
	mustHost(t, m, "evalGo", func(args []any) (any, error) {
		return m.Eval(bg, args[0].(string), EvalGlobal)
	})
	mustHost(t, m, "callGo", func(args []any) (any, error) {
		return m.Call(bg, args[0].(string), args[1:]...)
	})
	b := NewBuiltin("viaBuiltin", 1, func(a Args) (Value, error) {
		s, ok := a.String(0)
		if !ok {
			return Value{}, errors.New("not a string")
		}
		return a.VM().EvalValue(bg, s, EvalGlobal)
	})
	defineBuiltin(t, m, "viaBuiltin", b)
	v, err := m.Eval(bg, `evalGo("callGo('Math.max', 1, viaBuiltin('evalGo(\"40 + 2\")'))")`, EvalGlobal)
	if err != nil || v != 42 {
		t.Fatalf("nested calls: %v, %v, want 42", v, err)
	}
}

// A Go function that javascript called may hand the VM to another goroutine
// and wait for it: the call of that goroutine is a call of the function.
func TestGoFunctionWaitsForGoroutine(t *testing.T) {
	m := newTestVM(t)
	mustHost(t, m, "elsewhere", func(args []any) (any, error) {
		var v any
		var err error
		done := make(chan struct{})
		go func() {
			defer close(done)
			v, err = m.Eval(bg, args[0].(string), EvalGlobal)
		}()
		<-done
		return v, err
	})
	v, err := m.Eval(bg, `elsewhere("6 * 7") + elsewhere("1")`, EvalGlobal)
	if err != nil || v != 43 {
		t.Fatalf("got %v, %v, want 43", v, err)
	}
}

// VMs passed between goroutines one call at a time, as a pool passes them,
// never panic.
func TestVMHandOff(t *testing.T) {
	pool := make(chan *VM, 2)
	for range 2 {
		pool <- newTestVM(t)
	}
	var wg sync.WaitGroup
	errs := make(chan error, 8)
	for g := range 8 {
		wg.Go(func() {
			for i := range 200 {
				m := <-pool
				v, err := m.Call(bg, `(a, b) => a + b`, g, i)
				pool <- m
				if err != nil || v != g+i {
					errs <- fmt.Errorf("goroutine %d, call %d: %v, %v", g, i, v, err)
					return
				}
			}
		})
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
}

// A call that two goroutines start at once on an idle VM runs on one of
// them, and panics on the others.
func TestConcurrentStartPanics(t *testing.T) {
	for range 20 {
		m := newTestVM(t)
		var wg sync.WaitGroup
		var mu sync.Mutex
		var ran, panicked int
		start := make(chan struct{})
		for range 4 {
			wg.Go(func() {
				<-start
				p := panicOf(func() {
					if _, err := m.Eval(bg, `(() => { let s = 0; for (let i = 0; i < 1e5; i++) s += i; return s })()`, EvalGlobal); err != nil {
						t.Error(err)
					}
				})
				mu.Lock()
				defer mu.Unlock()
				switch s, _ := p.(string); {
				case p == nil:
					ran++
				case strings.Contains(s, "two goroutines"):
					panicked++
				default:
					t.Errorf("panic %v", p)
				}
			})
		}
		close(start)
		wg.Wait()
		if ran+panicked != 4 || ran == 0 {
			t.Fatalf("%d calls ran and %d panicked, want 4 in all and one ran at least", ran, panicked)
		}
		if v, err := m.Eval(bg, `1 + 1`, EvalGlobal); err != nil || v != 2 {
			t.Fatalf("Eval after: %v, %v", v, err)
		}
	}
}

// A Go function that javascript called hands the VM to another goroutine and
// returns while that goroutine runs a call in it: the Go function cannot
// take the VM back, so the call that got to it panics, and the VM takes
// only Close from then on: Eval, RunGC and SetEvalTimeout refuse it.
func TestGoFunctionReturnsWhileLent(t *testing.T) {
	if raceEnabled {
		// The two goroutines use the VM at once on purpose, which is the
		// misuse the guard catches in this order only (claim in entry.go):
		// the race detector reports it, as it should.
		t.Skip("the two goroutines race on the VM on purpose")
	}
	for _, how := range []string{"return", "MarshalJSON"} {
		t.Run(how, func(t *testing.T) {
			m, err := NewVM(nil)
			if err != nil {
				t.Fatal(err)
			}
			running := make(chan struct{})
			if err := m.RegisterFunc("running", func() { close(running) }, false); err != nil {
				t.Fatal(err)
			}
			other := make(chan error, 1)
			handOff := func() {
				go func() {
					_, err := m.Eval(bg, `running(); for (;;) {}`, EvalGlobal)
					other <- err
				}()
				<-running
				waitUse(m, useBusy)
			}
			var p any
			switch how {
			case "return":
				mustHost(t, m, "handOff", func([]any) (any, error) {
					handOff()
					return nil, nil
				})
				p = panicOf(func() { m.Eval(bg, `handOff()`, EvalGlobal) })
			case "MarshalJSON":
				p = panicOf(func() { m.Call(bg, `JSON.stringify`, marshalFunc(handOff)) })
			}
			if !isOverlap(p) {
				t.Errorf("the call of the Go function panicked with %v, want %q", p, overlapMessage)
			}
			m.interrupt()
			var e *Error
			if err := <-other; !errors.As(err, &e) || !e.interrupted {
				t.Errorf("the call of the other goroutine: %v, want an interrupted error", err)
			}
			for name, f := range map[string]func(){
				"Eval":           func() { m.Eval(bg, `1`, EvalGlobal) },
				"GC":             func() { m.GC(bg, FullGC) },
				"SetEvalTimeout": func() { m.setEvalTimeout(0) },
			} {
				if p := panicOf(f); !isOverlap(p) {
					t.Errorf("%s after: %v, want %q", name, p, overlapMessage)
				}
			}
			if err := m.Close(); err != nil {
				t.Fatalf("Close: %v", err)
			}
		})
	}
}

// isOverlap reports whether p is the panic of a VM two goroutines used at once.
func isOverlap(p any) bool {
	_, ok := p.(*overlapError)
	return ok
}

// A MarshalJSON that panics with what an overlap panics with, caught before
// from another VM, or its message, leaves the VM it ran on as it was: only
// the overlap of that VM is one.
func TestCaughtOverlapPanicAgain(t *testing.T) {
	for _, again := range []any{&overlapError{}, overlapMessage} {
		m, err := NewVM(nil)
		if err != nil {
			t.Fatal(err)
		}
		if p := panicOf(func() { m.Call(bg, `JSON.stringify`, marshalFunc(func() { panic(again) })) }); p != again {
			t.Errorf("Call: panic %v, want %v", p, again)
		}
		if v, err := m.Eval(bg, `1 + 1`, EvalGlobal); err != nil || v != 2 {
			t.Errorf("Eval after: %v, %v", v, err)
		}
		if err := m.Close(); err != nil {
			t.Errorf("Close: %v", err)
		}
	}
}

// marshalFunc is an argument whose MarshalJSON runs f.
type marshalFunc func()

func (f marshalFunc) MarshalJSON() ([]byte, error) {
	f()
	return []byte(`1`), nil
}

// A Close of another goroutine while Close runs the functions of OnClose, and
// a Close from one of them, return nil: the VM is closed. Neither races.
func TestCloseDuringOnClose(t *testing.T) {
	m, err := NewVM(nil)
	if err != nil {
		t.Fatal(err)
	}
	inOnClose, release := make(chan struct{}), make(chan struct{})
	m.OnClose(func() {
		if err := m.Close(); err != nil {
			t.Errorf("Close from OnClose: %v", err)
		}
		close(inOnClose)
		<-release
	})
	first := make(chan error, 1)
	go func() { first <- m.Close() }()
	<-inOnClose
	if err := m.Close(); err != nil {
		t.Errorf("Close of another goroutine during OnClose: %v", err)
	}
	if _, err := m.Eval(bg, `1`, EvalGlobal); !errors.Is(err, ErrClosed) {
		t.Errorf("Eval during OnClose: %v, want ErrClosed", err)
	}
	close(release)
	if err := <-first; err != nil {
		t.Fatalf("Close: %v", err)
	}
}

// Compile and Close on two goroutines: one of them panics with the message of
// two goroutines, or Close comes first and Compile returns ErrClosed, or
// Compile comes first and both run. Compile holds the VM until the bytecode
// is written: Close never frees the function it is writing.
func TestCompileAndClose(t *testing.T) {
	for range 200 {
		m, err := NewVM(nil)
		if err != nil {
			t.Fatal(err)
		}
		var wg sync.WaitGroup
		var compiled, closed any
		start := make(chan struct{})
		wg.Go(func() {
			<-start
			compiled = panicOf(func() {
				if _, err := m.Compile(bg, `function f() { return [1, 2, 3].map(x => x * 2) }`, EvalGlobal); err != nil && !errors.Is(err, ErrClosed) {
					t.Error(err)
				}
			})
		})
		wg.Go(func() {
			<-start
			closed = panicOf(func() {
				if err := m.Close(); err != nil {
					t.Error(err)
				}
			})
		})
		close(start)
		wg.Wait()
		for _, p := range []any{compiled, closed} {
			if s, _ := p.(string); p != nil && p != closedPanic && !strings.Contains(s, "two goroutines used one VM at the same time") {
				t.Fatalf("panic %v", p)
			}
		}
		if closed != nil {
			m.Close()
		}
	}
}
