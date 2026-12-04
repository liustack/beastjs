// Copyright (c) 2026 The liustack/beastjs Authors.
// SPDX-License-Identifier: MIT
// Use of this source code is governed by the MIT license in LICENSE at the
// root of this repository.

package beastjs // import "github.com/liustack/beastjs"

import (
	"bytes"
	"strings"
	"sync"
	"testing"
)

// sharedPad is the size of the comment in big, so that its source is far
// larger than anything else a VM of sharedScript holds.
const sharedPad = 256 << 10

// sharedScript has functions of every kind, nested ones among them, one that
// throws two calls down and one that makes a stack, and big, whose source is
// sharedPad bytes of comment.
var sharedScript = `function outer(a, b) {
	// a comment the source keeps
	const inner = (x) => x + a;
	class Point {
		constructor(x) { this.x = x }
		get double() { return this.x * 2 }
		static make() { return new Point(1) }
	}
	return { inner, Point, method() { return b }, async run() { await 0; return a } };
}
function thrower() {
	const f = () => { throw new Error('deep') };
	return f();
}
function stackHere() { return new Error('here').stack }
function big() { /*` + strings.Repeat("x", sharedPad) + `*/ return 1 }
globalThis.shared = { outer, thrower, stackHere, big, o: outer(1, 2) };
`

// sharedProbe is what a VM of sharedScript shows of its functions: their
// text, a stack thrown two calls down and a stack made in a function.
const sharedProbe = `JSON.stringify([
	String(shared.outer), String(shared.o.inner), String(shared.o.Point),
	String(shared.o.method), String(shared.o.run), String(shared.o.Point.make),
	String(Object.getOwnPropertyDescriptor(shared.o.Point.prototype, 'double').get),
	String(shared.thrower), String(shared.big),
	(() => { try { shared.thrower() } catch (e) { return e.stack } })(),
	shared.stackHere(),
	new Function('return 1').toString(),
])`

func compileShared(t testing.TB) []byte {
	t.Helper()
	m, err := NewVM(nil)
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	code, err := m.Compile(bg, sharedScript, EvalGlobal)
	if err != nil {
		t.Fatal(err)
	}
	return code
}

func newSharedBytecode(t testing.TB, code []byte) *SharedBytecode {
	t.Helper()
	b, err := NewSharedBytecode(code)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// The bytes stay while a VM that loaded them is open, after Close of the
// SharedBytecode, and go with the last of them. Loading after Close fails.
func TestSharedBytecodeLifetime(t *testing.T) {
	code := compileShared(t)
	shared := newSharedBytecode(t, code)
	if got := shared.Len(); got != len(code) {
		t.Fatalf("Len %d, want %d", got, len(code))
	}
	want := evalString(t, newTestVMWith(t, code), sharedProbe)

	var vms []*VM
	for range 2 {
		m, err := NewVM(nil)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := m.EvalSharedBytecode(bg, shared); err != nil {
			t.Fatal(err)
		}
		vms = append(vms, m)
	}
	if err := shared.Close(); err != nil {
		t.Fatal(err)
	}
	if err := shared.Close(); err != nil {
		t.Fatalf("a second Close: %v", err)
	}
	if shared.s.p == 0 {
		t.Fatal("Close freed the bytes while VMs that loaded them are open")
	}
	m, err := NewVM(nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.EvalSharedBytecode(bg, shared); err == nil {
		t.Error("EvalSharedBytecode after Close did not fail")
	}
	m.Close()

	for i, m := range vms {
		if got := evalString(t, m, sharedProbe); got != want {
			t.Errorf("VM %d after Close of the bytecode shows\n%s\nwant\n%s", i, got, want)
		}
		if err := m.Close(); err != nil {
			t.Fatal(err)
		}
	}
	if shared.s.p != 0 || shared.s.refs != 0 {
		t.Fatalf("after the last VM closed: p %#x, refs %d", shared.s.p, shared.s.refs)
	}
}

// A VM that loads the same bytecode again, after a load that worked or one
// that failed half way, keeps one hold on it, so that the loads of one VM do
// not grow what the VM keeps outside its memory limit. Loading it after its
// Close still fails.
func TestSharedBytecodeOneHoldPerVM(t *testing.T) {
	code := compileShared(t)
	at := bytes.Index(code, []byte(strings.Repeat("x", 64)))
	if at < 0 {
		t.Fatal("no source of big in the bytecode")
	}
	good := newSharedBytecode(t, code)
	short := newSharedBytecode(t, code[:at+sharedPad/2])
	m := newBareTestVM(t)
	for range 3 {
		if _, err := m.EvalSharedBytecode(bg, good); err != nil {
			t.Fatal(err)
		}
		if _, err := m.EvalSharedBytecode(bg, short); err == nil {
			t.Fatal("truncated bytecode loaded")
		}
	}
	if len(m.shared) != 2 || good.s.refs != 2 || short.s.refs != 2 {
		t.Fatalf("after 3 loads of each by one VM: %d held, refs %d and %d, want 2, 2 and 2", len(m.shared), good.s.refs, short.s.refs)
	}
	for _, b := range []*SharedBytecode{good, short} {
		if err := b.Close(); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := m.EvalSharedBytecode(bg, good); err == nil {
		t.Error("EvalSharedBytecode after Close did not fail on a VM that holds the bytes")
	}
	if err := m.Close(); err != nil {
		t.Fatal(err)
	}
	if good.s.p != 0 || good.s.refs != 0 || short.s.p != 0 || short.s.refs != 0 {
		t.Fatalf("after the VM closed: p %#x and %#x, refs %d and %d", good.s.p, short.s.p, good.s.refs, short.s.refs)
	}
}

func newTestVMWith(t *testing.T, code []byte) *VM {
	t.Helper()
	m := newTestVM(t)
	if _, err := m.EvalBytecode(bg, code); err != nil {
		t.Fatal(err)
	}
	return m
}

// Bytecode that ends inside a source text fails as a copy of it fails.
func TestSharedBytecodeTruncated(t *testing.T) {
	code := compileShared(t)
	at := bytes.Index(code, []byte(strings.Repeat("x", 64)))
	if at < 0 {
		t.Fatal("no source of big in the bytecode")
	}
	short := code[:at+sharedPad/2]

	copied := newTestVM(t)
	_, want := copied.EvalBytecode(bg, short)
	if want == nil {
		t.Fatal("a copy of truncated bytecode loaded")
	}
	shared := newSharedBytecode(t, short)
	defer shared.Close()
	m := newTestVM(t)
	_, err := m.EvalSharedBytecode(bg, shared)
	if err == nil || err.Error() != want.Error() {
		t.Fatalf("got %v, want %v", err, want)
	}
}

// VMs on several goroutines load and read the same bytes at once.
func TestSharedBytecodeConcurrent(t *testing.T) {
	code := compileShared(t)
	shared := newSharedBytecode(t, code)
	want := evalString(t, newTestVMWith(t, code), sharedProbe)
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			for range 4 {
				m, err := NewVM(nil)
				if err != nil {
					t.Error(err)
					return
				}
				if _, err := m.EvalSharedBytecode(bg, shared); err != nil {
					t.Error(err)
				} else if v, err := m.Eval(bg, sharedProbe, EvalGlobal); err != nil || v != want {
					t.Errorf("got %v, %v", v, err)
				}
				m.Close()
			}
		})
	}
	wg.Wait()
	if err := shared.Close(); err != nil {
		t.Fatal(err)
	}
	if shared.s.p != 0 {
		t.Fatal("the bytes stayed after the last VM and Close")
	}
}

// The rule of the polls is checked on the first load of a SharedBytecode that
// reads, and not again on the loads after it: the bytes are the same.
// Bytes that do not read are not marked, and keep failing.
func TestSharedBytecodeChecksOnce(t *testing.T) {
	b, err := NewSharedBytecode(compileShared(t))
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	if b.s.checked.Load() {
		t.Fatal("a new SharedBytecode is marked checked")
	}
	var want string
	for i := range 3 {
		m, err := NewVM(nil)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := m.EvalSharedBytecode(bg, b); err != nil {
			t.Fatalf("load %d: %v", i, err)
		}
		if !b.s.checked.Load() {
			t.Fatalf("not marked checked after load %d", i)
		}
		got, err := m.Eval(bg, sharedProbe, EvalGlobal)
		if err != nil {
			t.Fatal(err)
		}
		if s, _ := got.(string); i == 0 {
			want = s
		} else if s != want {
			t.Fatalf("load %d shows %q, the first showed %q", i, s, want)
		}
		m.Close()
	}

	bad, err := NewSharedBytecode([]byte("not bytecode at all"))
	if err != nil {
		t.Fatal(err)
	}
	defer bad.Close()
	for i := range 2 {
		m, err := NewVM(nil)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := m.EvalSharedBytecode(bg, bad); err == nil {
			t.Fatalf("load %d of bytes that are no bytecode worked", i)
		}
		if bad.s.checked.Load() {
			t.Fatalf("bytes that do not read are marked checked after load %d", i)
		}
		m.Close()
	}
}
