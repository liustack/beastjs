// Copyright (c) 2026 The liustack/beastjs Authors.
// SPDX-License-Identifier: MIT
// Use of this source code is governed by the MIT license in LICENSE at the
// root of this repository.

//go:build eng_liustack

package engine

import "github.com/liustack/beastjs"

const liustackName = "liustack-beastjs"

var liustackNotes = []string{
	"Intl, Temporal and URL are those every VM of the module has.",
}

// registerGoPackages adds nothing: NewVM gives every VM Intl, Temporal and URL.
func registerGoPackages(*beastjs.VM) error { return nil }
