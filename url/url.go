// Copyright (c) 2026 The liustack/beastjs Authors.
// SPDX-License-Identifier: MIT
// Use of this source code is governed by the MIT license in LICENSE at the
// root of this repository.

// Package url gave a [beastjs.VM] URL and URLSearchParams, before
// [beastjs.NewVM] gave them to every VM.
//
// Deprecated: [beastjs.NewVM] gives every VM URL and URLSearchParams.
// Register does nothing, and goes away in a later release.
package url // import "github.com/liustack/beastjs/url"

import "github.com/liustack/beastjs"

// Register does nothing and returns nil: [beastjs.NewVM] already gives vm
// URL and URLSearchParams.
//
// Deprecated: drop the call.
func Register(vm *beastjs.VM) error { return nil }
