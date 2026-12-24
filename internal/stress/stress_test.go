// Copyright (c) 2026 The liustack/beastjs Authors.
// SPDX-License-Identifier: MIT
// Use of this source code is governed by the MIT license in LICENSE at the
// root of this repository.

package main

import (
	"context"
	"crypto/sha256"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/liustack/beastjs"
)

var (
	stressDuration = flag.Duration("stress-duration", 0, "how long TestStress renders (default: 4s, 2s with -short)")
	stressWorkers  = flag.Int("stress-workers", 2, "the workers of TestStress")
)

// TestStress is a short run of the program: every check of a long run, on
// fewer renders, and the CPU profile with the labels of each render. A
// longer run with -stress-duration, as under the race detector, takes no
// profile: the profile keeps each set of labels it saw, and with the id of
// each new VM among them it grows the Go heap for the whole run, which the
// check of drift takes for a leak.
//
//	CGO_ENABLED=1 go test -race -run TestStress ./internal/stress -args -stress-duration 10m
func TestStress(t *testing.T) {
	d := *stressDuration
	profile := d == 0
	if d == 0 {
		d = 4 * time.Second
		if testing.Short() {
			d = 2 * time.Second
		}
	}
	c := config{
		duration: d, workers: *stressWorkers, churn: 1, kinds: []string{"store", "wb", "mui"},
		renderTimeout: time.Minute, measureEvery: 16,
		oom: 12, timeout: 12, interrupt: 12, kill: 5,
		tolerance: 0.05, slack: 1 << 20, maxLog: 50, log: t.Output(),
	}
	if profile {
		c.cpuprofile = filepath.Join(t.TempDir(), "cpu.prof")
	}
	if err := run(c); err != nil {
		t.Fatal(err)
	}
	if !profile {
		return
	}
	if fi, err := os.Stat(c.cpuprofile); err != nil || fi.Size() == 0 {
		t.Fatalf("the CPU profile: %v", err)
	}
}

// What a render gave is classified by the error and the fields the
// documented errors have, and the HTML by its hash.
func TestClassify(t *testing.T) {
	p := &page{name: "p", hash: sha256.Sum256([]byte("<p>ok</p>"))}
	killed := makeKilled(t)
	interrupted := makeStop(t, &beastjs.Options{Timeout: time.Millisecond}, `for (;;) {}`)
	oom := makeStop(t, &beastjs.Options{MemoryLimit: 4 << 20}, `const a = []; for (;;) a.push({})`)
	for _, c := range []struct {
		name string
		html string
		err  error
		want outcome
	}{
		{"html", "<p>ok</p>", nil, outHTML},
		{"other html", "<p>no</p>", nil, outWrongHTML},
		{"interrupted", "", interrupted, outInterrupted},
		{"out of memory", "", oom, outOOM},
		{"killed", "", killed, outKilled},
		{"thrown", "", &beastjs.Error{Name: "TypeError", Message: "x is undefined"}, outThrown},
		{"budget", "", errBudget, outBudget},
		{"unresolved", "", errUnresolved, outUnresolved},
		{"result", "", &resultError{`{"error":"x"}`}, outResult},
		{"go error", "", errors.New("something else"), outOther},
		{"wrapped", "", fmt.Errorf("render: %w", interrupted), outInterrupted},
		{"a thrown error named as a stop", "", &beastjs.Error{Name: "InternalError", Message: "interrupted"}, outThrown},
	} {
		if got, _ := classify(p, c.html, c.err); got != c.want {
			t.Errorf("%s: %s, want %s", c.name, outcomeNames[got], outcomeNames[c.want])
		}
	}
}

// makeStop runs js in a new VM that set sets up, and returns the error of the
// stop that ends it.
func makeStop(t *testing.T, o *beastjs.Options, js string) error {
	vm, err := beastjs.NewVM(o)
	if err != nil {
		t.Fatal(err)
	}
	defer vm.Close()
	_, err = vm.Eval(context.Background(), js)
	if err == nil {
		t.Fatalf("%s ran to its end", js)
	}
	return err
}

// makeKilled kills a script, which only the engine can do, and returns the
// error of the call. The script asks for its own stop, by a Go function that
// cancels the context of the call, and then enters a loop that reads no stop:
// a stop asked for by a clock may come before the loop, where the script
// still reads it and ends as stopped, not killed.
func makeKilled(t *testing.T) error {
	vm, err := beastjs.NewVM(nil)
	if err != nil {
		t.Fatal(err)
	}
	defer vm.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := vm.SetGlobal("stop", func() { cancel() }); err != nil {
		t.Fatal(err)
	}
	_, err = vm.Eval(ctx, `stop(); Array.prototype.lastIndexOf.call({ length: 2 ** 31 - 1 }, -1)`)
	if !errors.Is(err, beastjs.ErrBroken) {
		t.Fatalf("the loop gave %v, want a kill", err)
	}
	return err
}

// A render gives its HTML or the error of the stop it was given, and a page
// error is none of these (a VM that went on after a stop and gives one is
// closed, see step).
func TestAllowed(t *testing.T) {
	for o := range nOps {
		for x := range nOutcomes {
			want := x == outHTML
			switch {
			case x == outInterrupted:
				want = o == opTimeout || o == opInterrupt || o == opKill
			case x == outBudget:
				want = o == opTimeout || o == opKill
			case x == outOOM:
				want = o == opOOM
			case x == outKilled:
				want = o == opKill
			case x == outAborted:
				want = o == opAbort
			}
			if got := allowed(o, x); got != want {
				t.Errorf("%s, %s: %v, want %v", opNames[o], outcomeNames[x], got, want)
			}
			if got, want := pageError(x), x == outThrown || x == outUnresolved || x == outResult; got != want {
				t.Errorf("%s: a page error %v, want %v", outcomeNames[x], got, want)
			}
		}
	}
}

// The check of drift passes a flat series and one that moves within the
// tolerance, and fails one that grows past it.
func TestDrift(t *testing.T) {
	rows := func(f func(i int) int64) []sample {
		var rs []sample
		for i := range 30 {
			r := sample{t: time.Duration(i) * time.Second, steadyN: 1}
			v := f(i)
			r.steadyKept, r.steadySize, r.engine, r.totals.Heap, r.goLive = v, v, v, v, v
			rs = append(rs, r)
		}
		return rs
	}
	c := config{warmup: 5 * time.Second, tolerance: 0.05, slack: 0, log: io.Discard}
	for _, tc := range []struct {
		name string
		f    func(i int) int64
		ok   bool
	}{
		{"flat", func(int) int64 { return 40 << 20 }, true},
		{"noise", func(i int) int64 { return 40<<20 + int64(i%3)<<18 }, true},
		{"a leak", func(i int) int64 { return 40<<20 + int64(i)<<20 }, false},
	} {
		err := (&series{rows: rows(tc.f)}).drift(c)
		if (err == nil) != tc.ok {
			t.Errorf("%s: %v", tc.name, err)
		}
		if err != nil && !strings.Contains(err.Error(), "steady_kept") {
			t.Errorf("%s: the error names no measure: %v", tc.name, err)
		}
	}
}
