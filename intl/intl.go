// Copyright (c) 2026 The liustack/beastjs Authors.
// SPDX-License-Identifier: MIT
// Use of this source code is governed by the MIT license in LICENSE at the
// root of this repository.

// Package intl gave a [beastjs.VM] Intl, before [beastjs.NewVM] gave it to
// every VM.
//
// Deprecated: [beastjs.NewVM] gives every VM Intl, with the toLocale*
// methods and localeCompare that use it. Register does nothing, and goes
// away in a later release.
package intl // import "github.com/liustack/beastjs/intl"

import "github.com/liustack/beastjs"

// Register does nothing and returns nil: [beastjs.NewVM] already gives vm
// Intl, with the toLocale* methods and localeCompare that use it.
// [beastjs.VM.SetTimeZone] sets its default time zone.
//
// Deprecated: drop the call.
func Register(vm *beastjs.VM) error { return nil }
