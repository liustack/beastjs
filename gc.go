// Copyright (c) 2026 The liustack/beastjs Authors.
// SPDX-License-Identifier: MIT
// Use of this source code is governed by the MIT license in LICENSE at the
// root of this repository.

package beastjs // import "github.com/liustack/beastjs"

// Collecting garbage, and the jobs a collection queues.

import (
	"context"
	"fmt"
)

// GCKind is what [VM.GC] collects.
type GCKind int

const (
	// FullGC collects every object, cycles too, and gives the small blocks
	// the runtime keeps for reuse back to its arenas. The GC threshold is
	// then 1.5 times what is left, unless it is [NoLimit].
	FullGC GCKind = iota
	// YoungGC collects the cycles among the objects made since the last
	// collection, young or full, and makes those it keeps old. It takes time
	// in proportion to the young objects, which suits a collection after
	// each render. It frees less than FullGC: a cycle through an old object,
	// and the value of a WeakMap entry whose map is reachable or old, wait
	// for the next full one, so run FullGC now and then too. It leaves the
	// GC threshold as it is.
	YoungGC
)

// GC frees what javascript can no longer reach, then runs the jobs that are
// queued, the callbacks of a FinalizationRegistry whose targets the
// collection freed among them, until none is left, as RunUntilIdle does
// under ctx, but with no wait for an async Go function. Run it between two
// calls, as a pool does after a render: what javascript runs then is app
// code, and would otherwise run at the start of the next call.
//
// The collection runs no javascript and cannot stop, and the eval timeout
// counts only the callbacks: it starts once the collection is over. The
// deadline of ctx counts the collection too. A ctx that is done before GC
// starts returns its error and collects nothing, and one that ends during
// the collection returns its error. Either is a stop, as one while the
// callbacks run: the jobs queued are dropped, the callbacks among them.
//
// A callback that throws does not stop the others, and the first such
// exception is the error, as for [VM.RunUntilIdle]: the VM is good
// after it. A stop while the callbacks run, or running out of memory, is
// the error of a stop, and the VM is as after any stop (docs/reference/api.md):
// good for more calls, with the jobs left dropped. A VM a kill or a fault of
// the engine left good only for Close returns an error that matches
// [ErrBroken], also when the fault is in the collection: close it. A closed
// VM returns [ErrClosed].
//
// Called from a Go function that javascript called, GC only collects: the
// jobs queued, the callbacks among them, run after the script, at the next
// RunUntilIdle or GC of the program, as promise jobs never run in the
// middle of a script.
//
// When to collect, young or full, and what GC threshold to set, is the
// program's to choose: ExampleVM_GC shows what tifa's pool does.
func (m *VM) GC(ctx context.Context, kind GCKind) error {
	if kind != FullGC && kind != YoungGC {
		return fmt.Errorf("beastjs: GC of a kind %d, neither FullGC nor YoungGC", kind)
	}
	if ctx == nil {
		return errNilCtx
	}
	nested, err := m.collectIn(ctx, kind)
	if err != nil || nested {
		return err
	}
	_, err = m.runPending(ctx)
	return err
}

// collect runs the collection of GC in an entry of its own, with no
// deadline and no kill, as Close runs the frees: the error of a VM that
// takes no call or of a ctx done already (a stop, stopUnentered), and a
// fault of the engine in the collection as an error that matches ErrBroken.
// Called from a Go function that javascript called, it collects inside
// that call.
func (m *VM) collect(ctx context.Context, kind GCKind) error {
	_, err := m.collectIn(ctx, kind)
	return err
}

// collectIn is collect, and reports whether it ran inside a call, which it
// reads with m claimed.
func (m *VM) collectIn(ctx context.Context, kind GCKind) (nested bool, err error) {
	defer m.unclaim(m.holdOpen())
	if err := m.usable(); err != nil {
		return false, err
	}
	nested = m.entered != 0
	if !nested {
		if cause := ctxEnded(ctx); cause != nil {
			return false, m.stopUnentered(cause)
		}
	}
	defer func() {
		if p := recover(); p != nil {
			// Inside a call the panic goes on up through the engine, as
			// any panic of a Go function that javascript called.
			if nested || m.h == nil || !m.h.Broken() || !isFault(p) {
				panic(p)
			}
			err = &faultError{p}
		}
	}()
	if kind == YoungGC {
		m.jsRunYoungGC()
	} else {
		m.jsRunGC()
	}
	return nested, nil
}
