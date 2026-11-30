// Copyright (c) 2026 The liustack/beastjs Authors.
// SPDX-License-Identifier: MIT
// Use of this source code is governed by the MIT license in LICENSE at the
// root of this repository.

package beastjs // import "github.com/liustack/beastjs"

import "testing"

// Two seeds of Math.random taken one after the other differ, whatever the
// clock reads: on the windows runners two readings of the clock 3 to 8 ms
// apart are often the same.
func TestVMSeedsDiffer(t *testing.T) {
	seen := map[uint64]bool{}
	for range 1000 {
		s := vmSeed()
		if s == 0 {
			t.Fatal("a seed of 0")
		}
		if seen[s] {
			t.Fatalf("seed %d came twice", s)
		}
		seen[s] = true
	}
}

// VMs made one after the other start Math.random at different places.
func TestVMsStartRandomApart(t *testing.T) {
	seen := map[string]bool{}
	for range 20 {
		m := newTestVM(t)
		r := evalString(t, m, `String(Math.random())`)
		if seen[r] {
			t.Fatalf("two VMs gave %s as their first Math.random()", r)
		}
		seen[r] = true
	}
}
