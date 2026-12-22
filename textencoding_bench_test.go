// Copyright (c) 2026 The liustack/beastjs Authors.
// SPDX-License-Identifier: MIT
// Use of this source code is governed by the MIT license in LICENSE at the
// root of this repository.

package beastjs

import "testing"

// BenchmarkText is an encode and a decode of a short name, of what a stream
// writes at a time, of the HTML of a page, in ASCII, Latin-1, mostly Chinese,
// and ASCII with a little Chinese.
func BenchmarkText(b *testing.B) {
	vm := newURLVM(b)
	for _, c := range []struct{ name, js string }{
		{"short", `'some-product-name'`},
		{"chunk", `'<li class="item">Tea &amp; cups</li>'.repeat(56)`},
		{"page ASCII", `'<li class="item">Tea &amp; cups</li>'.repeat(30000)`},
		{"page Latin-1", `'<li class="item">Thé, café</li>'.repeat(30000)`},
		{"page Chinese", `'<b>水火木金土日月年上下</b>'.repeat(30000)`},
		{"page mixed", `'<li class="item">Tea and cups 茶</li>'.repeat(30000)`},
	} {
		size, err := vm.Eval(bg, `var s = `+c.js+`, e = new TextEncoder(), d = new TextDecoder(), bytes = e.encode(s);
			function encode() { return e.encode(s).length; }
			function decode() { return d.decode(bytes).length; }
			bytes.length`)
		if err != nil {
			b.Fatal(err)
		}
		for _, name := range []string{"encode", "decode"} {
			b.Run(c.name+"/"+name, func(b *testing.B) {
				b.SetBytes(int64(size.(float64)))
				b.ReportAllocs()
				for range b.N {
					if _, err := vm.Call(bg, name); err != nil {
						b.Fatal(err)
					}
				}
			})
		}
	}
}

// BenchmarkTextFirst is a new VM, alone and with a first use of TextEncoder.
func BenchmarkTextFirst(b *testing.B) {
	for _, c := range []struct{ name, js string }{{"new VM", ``}, {"first use", `new TextEncoder().encode('a')`}} {
		b.Run(c.name, func(b *testing.B) {
			for range b.N {
				vm, err := NewVM(nil)
				if err != nil {
					b.Fatal(err)
				}
				if _, err := vm.Eval(bg, c.js+"; 1"); err != nil {
					b.Fatal(err)
				}
				vm.Close()
			}
		})
	}
}
