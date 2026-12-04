// Copyright (c) 2026 The liustack/beastjs Authors.
// SPDX-License-Identifier: MIT
// Use of this source code is governed by the MIT license in LICENSE at the
// root of this repository.

//go:build beastjs_nointl

package beastjs // import "github.com/liustack/beastjs"

import (
	"strings"
	"testing"
)

// A build with no Intl has no time zone to set.
func TestOptionsTimeZoneNoIntl(t *testing.T) {
	m, err := NewVM(&Options{TimeZone: "UTC"})
	if err == nil || !strings.Contains(err.Error(), "TimeZone") {
		t.Errorf("error %v", err)
	}
	if m != nil {
		m.Close()
	}
	if m, err = NewVM(&Options{}); err != nil {
		t.Fatal(err)
	}
	m.Close()
}
