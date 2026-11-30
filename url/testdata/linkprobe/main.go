// Copyright (c) 2026 The liustack/beastjs Authors.
// SPDX-License-Identifier: MIT
// Use of this source code is governed by the MIT license in LICENSE at the
// root of this repository.

// Command linkprobe uses URL and nothing else, with a host IDNA maps, for
// TestLinksOnlyNormalization to look at what it links.
package main

import (
	"github.com/liustack/beastjs"
	"github.com/liustack/beastjs/url"
)

func main() {
	vm, err := beastjs.NewVM()
	if err != nil {
		panic(err)
	}
	defer vm.Close()
	if err := url.Register(vm); err != nil {
		panic(err)
	}
	v, err := vm.Eval(`new URL('http://Bücher.example/').host`, beastjs.EvalGlobal)
	if err != nil {
		panic(err)
	}
	if v != "xn--bcher-kva.example" {
		panic(v)
	}
}
