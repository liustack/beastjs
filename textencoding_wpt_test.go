// Copyright (c) 2026 The liustack/beastjs Authors.
// SPDX-License-Identifier: MIT
// Use of this source code is governed by the MIT license in LICENSE at the
// root of this repository.

package beastjs

import "testing"

// textWPTPrelude is what the files of testdata/encoding/wpt ask of the page
// around them besides testdata/url/harness.js: common/sab.js and
// common/subset-tests.js of web-platform-tests, and the MessageChannel of one
// test, which detaches a buffer with it.
const textWPTPrelude = `
	var createBuffer = (type, length) => new globalThis[type](length);
	var setup = (f) => f();
	var subsetTest = (testFunc, fn, name) => testFunc(fn, name);
	var format_value = (v) => JSON.stringify(v);
	globalThis.MessageChannel = class {
		port1 = {postMessage(v, transfer) { for (const b of transfer) b.transfer(); }};
	};
	'ok'`

// TestTextWPT runs the tests of TextEncoder and TextDecoder of
// web-platform-tests in a VM (runWPT). textdecoder-labels.any.js gets the table
// of encodings with UTF-8 and windows-1252 only: TestTextLabels checks that
// every other label is refused.
func TestTextWPT(t *testing.T) {
	table := readFile(t, "testdata/encoding/wpt/resources/encodings.js")
	runWPT(t, "testdata/encoding", func(t *testing.T, vm *VM, name string) {
		urlEvalString(t, vm, textWPTPrelude)
		if _, err := vm.Eval(bg, table); err != nil {
			t.Fatal(err)
		}
		if name == "textdecoder-labels.any.js" {
			urlEvalString(t, vm, `for (const s of encodings_table) s.encodings = s.encodings.filter((e) => e.name === 'UTF-8' || e.name === 'windows-1252'); encodings_table.flatMap((s) => s.encodings.map((e) => e.name)).join()`)
		}
	})
}
