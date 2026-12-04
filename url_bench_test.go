// Copyright (c) 2026 The liustack/beastjs Authors.
// SPDX-License-Identifier: MIT
// Use of this source code is governed by the MIT license in LICENSE at the
// root of this repository.

package beastjs

import (
	"testing"
)

// BenchmarkURLShop is what a page of a shop does for each link, in a VM: a
// relative path against the origin, and the parts a router reads.
func BenchmarkURLShop(b *testing.B) {
	vm, err := NewVM(nil)
	if err != nil {
		b.Fatal(err)
	}
	defer vm.Close()
	f, err := vm.EvalValue(bg, `(function (path) {
		const u = new URL(path, 'http://localhost');
		u.pathname = '/zh-CN' + u.pathname;
		return u.protocol.length + u.username.length + u.password.length + u.origin.length + u.pathname.length + u.search.length + u.hash.length;
	})`, EvalGlobal)
	if err != nil {
		b.Fatal(err)
	}
	defer f.Free()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := f.Call(bg, UndefinedValue, "/products/some-product-name?page=2&sort=price"); err != nil {
			b.Fatal(err)
		}
	}
}
