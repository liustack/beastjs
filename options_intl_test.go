// Copyright (c) 2026 The liustack/beastjs Authors.
// SPDX-License-Identifier: MIT
// Use of this source code is governed by the MIT license in LICENSE at the
// root of this repository.

//go:build !beastjs_nointl

package beastjs // import "github.com/liustack/beastjs"

import "testing"

func TestOptionsTimeZone(t *testing.T) {
	m := newOptionsVM(t, &Options{TimeZone: "Europe/Prague"})
	v, err := m.Eval(bg, `new Intl.DateTimeFormat('en', {hour: 'numeric', minute: 'numeric', hourCycle: 'h23'}).format(0)`, EvalGlobal)
	if err != nil || v != "01:00" {
		t.Errorf("midnight UTC in Prague: %v, %v", v, err)
	}
}

// The default zone is UTC, whatever the host's.
func TestOptionsTimeZoneDefault(t *testing.T) {
	for _, o := range []*Options{nil, {TimeZone: ""}} {
		m := newOptionsVM(t, o)
		v, err := m.Eval(bg, `new Intl.DateTimeFormat('en', {hour: 'numeric', minute: 'numeric', hourCycle: 'h23'}).format(0)`, EvalGlobal)
		if err != nil || v != "00:00" {
			t.Errorf("midnight UTC: %v, %v", v, err)
		}
	}
}
