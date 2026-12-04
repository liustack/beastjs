// Copyright (c) 2026 The liustack/beastjs Authors.
// SPDX-License-Identifier: MIT
// Use of this source code is governed by the MIT license in LICENSE at the
// root of this repository.

// Command linkprobe uses URL in a build with the tag beastjs_nointl, for
// TestLinkedData to check that it links only the normalization data of
// go-intl, and that its VMs have no Intl and no Temporal.
package main

import (
	"context"

	"github.com/liustack/beastjs"
)

func main() {
	vm, err := beastjs.NewVM(nil)
	if err != nil {
		panic(err)
	}
	defer vm.Close()
	v, err := vm.Eval(context.Background(), `[new URL('http://Bücher.example/').host, typeof Intl, typeof Temporal].join()`, beastjs.EvalGlobal)
	if err != nil {
		panic(err)
	}
	if v != "xn--bcher-kva.example,undefined,undefined" {
		panic(v)
	}
}
