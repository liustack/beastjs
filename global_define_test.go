// Copyright (c) 2026 The liustack/beastjs Authors.
// SPDX-License-Identifier: MIT
// Use of this source code is governed by the MIT license in LICENSE at the
// root of this repository.

package beastjs // import "github.com/liustack/beastjs"

import "testing"

// Object.defineProperty on a data property of the global object keeps the
// rules of a read-only property: NaN, undefined and a var made read-only take
// no other value, and the writable attribute changes as on any object.
// engine/test/compare/global_define_property.txt is what Node 24 prints for
// engine/test/compare/global_define_property.js.
func TestGlobalDefineProperty(t *testing.T) {
	checkCompareFile(t, "global_define_property")
}
