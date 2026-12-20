// Copyright (c) 2026 The liustack/beastjs Authors.
// SPDX-License-Identifier: MIT
// Use of this source code is governed by the MIT license in LICENSE at the
// root of this repository.

//go:build go1.28 && !beastjs_anygo

package goversion

// The engine is checked with Go 1.26 and 1.27. A newer Go stops here, with
// this name in the error. Moving the line above to the next version is the
// last step of docs/internals/upgrading.md. docs/start/go-versions.md#go-versions
// tells the user what to do.
var _ = this_beastjs_release_checked_up_to_go1_27_update_beastjs_or_use_tags_beastjs_anygo
