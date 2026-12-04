// Copyright (c) 2026 The liustack/beastjs Authors.
// SPDX-License-Identifier: MIT
// Use of this source code is governed by the MIT license in LICENSE at the
// root of this repository.

//go:build beastjs_nointl

package beastjs

import (
	"errors"
	"strings"
	"testing"
)

// TestNoIntlBuild: a VM of a build with the tag beastjs_nointl has URL and
// URLSearchParams and no Intl and no Temporal, a locale given to a method of
// the engine throws a TypeError that names the tag, and SetTimeZone fails.
func TestNoIntlBuild(t *testing.T) {
	m := newTestVM(t)
	if got := evalString(t, m, `[typeof URL, typeof URLSearchParams, typeof Intl, typeof Temporal, new URL('b', 'https://a/').href].join()`); got != "function,function,undefined,undefined,https://a/b" {
		t.Fatalf("got %s", got)
	}
	_, err := m.Eval(bg, `(1.5).toLocaleString('de')`, EvalGlobal)
	var e *Error
	if !errors.As(err, &e) || e.Name != "TypeError" || !strings.Contains(e.Message, "beastjs_nointl") {
		t.Fatalf("toLocaleString('de'): got %v, want a TypeError that names the tag", err)
	}
	if got := evalString(t, m, `(1.5).toLocaleString()`); got != "1.5" {
		t.Fatalf("toLocaleString(): got %s", got)
	}
	if err := m.SetTimeZone("UTC"); err == nil || !strings.Contains(err.Error(), "beastjs_nointl") {
		t.Fatalf("SetTimeZone: got %v, want an error that names the tag", err)
	}
}
