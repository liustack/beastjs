// Copyright (c) 2026 The liustack/beastjs Authors.
// SPDX-License-Identifier: MIT
// Use of this source code is governed by the MIT license in LICENSE at the
// root of this repository.

package beastjs

// TextEncoder and TextDecoder, as the Encoding standard
// (https://encoding.spec.whatwg.org/) defines them, for UTF-8, which NewVM
// gives every VM. QuickJS has neither, and a bundle such as that of
// react-dom/server does not load without them. A TextDecoder also reads
// windows-1252, the encoding the standard means by ascii, latin1 and
// iso-8859-1: fontkit, which @react-pdf/renderer loads, makes such a decoder
// when it is loaded. No other encoding is there.
//
// They are built as URL is: the classes are javascript (textencoding.js), made
// the first time a script touches one of the two names, and the work on the
// text is in Go (textencoding_bridge.go). A page of HTML is several MiB, so no
// length is refused. What keeps the limits instead is the size of a piece:
// textencoding.js hands Go at most textPiece bytes of UTF-8 a call, in a loop
// of javascript that the polls of the engine stop, and each call of Go looks
// at the stop flag as it starts. What a script gets is made in the memory of
// the engine and counted by the memory limit as it grows. Go holds the text of
// one piece at a time, whatever the length of the input.
//
// The bytes of a Uint8Array reach Go as base64, which toBase64, fromBase64 and
// setFromBase64 of the engine write and read. The functions of the C engine
// that give the address of the bytes of an ArrayBuffer (JS_GetArrayBuffer and
// the like) return nothing to Go: the generator leaves out the result of a
// function no Go code named when the engine was generated
// (internal/cengine/gocalls.txt). With their results, Go could work on the
// bytes where they are, and only fill and the loop of decode in
// textencoding.js, and the Builtins, would change.

import _ "embed"

//go:embed textencoding.js
var textShim string

//go:embed textencoding_stub.js
var textStub string

// textScript is textencoding.js and textStubScript textencoding_stub.js, each
// compiled once per process and loaded into every VM from one copy
// (builtinScript).
var (
	textScript     = builtinScript{Src: &textShim}
	textStubScript = builtinScript{Src: &textStub}
)

// textGlobals are the names installTextEncoding puts on the global object, in
// the order of what textencoding_stub.js returns.
var textGlobals = [2]string{"TextEncoder", "TextDecoder"}

// installTextEncoding puts TextEncoder and TextDecoder on global, the global
// object of m, before any code of a page runs, each made at its first touch.
func (m *VM) installTextEncoding(global Value) error {
	return m.installLazy(global, &textStubScript, textLoadBuiltin, textGlobals[:])
}

// textLoadBuiltin loads textencoding.js on the VM of its call, for
// textencoding_stub.js, and returns in an array the function it is and the
// Builtins of textBridge, which it is a function of. textencoding.js calls no
// code of the page, so no load starts while another one of the same VM runs.
var textLoadBuiltin = newCheckedBuiltin("load", 0, func(a Args) (Value, error) {
	vm := a.VM()
	if h := textLoadHook; h != nil {
		h()
	}
	vals := make([]Value, 0, 1+len(textBridge))
	defer func() {
		for i := range vals {
			vals[i].Free()
		}
	}()
	f, err := textScript.Load(vm)
	if err != nil {
		return Value{}, err
	}
	vals = append(vals, f)
	for _, b := range textBridge {
		v, err := vm.builtinValue(b)
		if err != nil {
			return Value{}, err
		}
		vals = append(vals, v)
	}
	return vm.NewArray(vals...)
})

// textLoadHook, when a test sets it, is called for each load of
// textencoding.js.
var textLoadHook func()
