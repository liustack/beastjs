// Copyright (c) 2026 The liustack/beastjs Authors.
// SPDX-License-Identifier: MIT
// Use of this source code is governed by the MIT license in LICENSE at the
// root of this repository.

//go:build eng_liustackpolyfill

package engine

import "github.com/liustack/beastjs"

const liustackName = "liustack-beastjs-polyfill"

var liustackNotes = []string{
	"Built with the tag beastjs_nointl: the VM has no Intl and no Temporal, so the run gets the polyfills an engine without them gets (tifa/run.sh). URL is in every build.",
}

// registerGoPackages adds nothing: this build is the engine with URL only.
func registerGoPackages(*beastjs.VM) error { return nil }
