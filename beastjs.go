// Copyright (c) 2026 The liustack/beastjs Authors.
// SPDX-License-Identifier: MIT
// Use of this source code is governed by the MIT license in LICENSE at the
// root of this repository.

// Package beastjs is a JavaScript engine written for Go programs that render
// pages on a server: pure Go, with no cgo and no shared library, so that it
// builds and cross-compiles as any Go package does. It runs ES2023, modules,
// async generators, Proxy and BigInt among it. The engine, which started
// from QuickJS, is written in C and ships as Go assembly that is checked in,
// so building the package needs no C compiler.
//
// # Values
//
// Most methods that give a javascript value come in pairs: the one whose name
// ends in Value returns a [Value] to Free, and the other returns a Go value
// that needs nothing, as [VM.Eval] and [VM.EvalValue], [VM.Call] and
// [VM.CallValue], [Value.Call] and [Value.CallValue], [Value.Get] and
// [Value.GetValue]. [VM.EvalFile], [VM.Await], [VM.GlobalObject] and the
// methods that make a value, such as [VM.NewObject], return only a Value. A
// Value is yours only when a method returns it, as [Value] says.
//
// # Intl, Temporal and URL
//
// Every VM has Intl, in every locale Chromium has, Temporal, URL and
// URLSearchParams, each made the first time a script uses it, and toLocale*
// and localeCompare use Intl. Without a locale they use en-US, and without a
// timeZone UTC, or the zone of [Options.TimeZone]. The time zone data is built
// in: the zoneinfo of the host is never read. A build with the tag
// beastjs_nointl leaves Intl and Temporal, their code and their data, out of
// the binary: its VMs have URL only, and a toLocale* method given a locale or
// options throws a TypeError.
//
// # Platforms
//
// The package builds for darwin/amd64, darwin/arm64, linux/amd64,
// linux/arm64, windows/amd64 and windows/arm64. A build for any other target
// stops with an error that names these.
//
// # Bytecode across versions
//
// The bytecode of [VM.Compile], which [SharedBytecode.Bytes] copies out to
// save, belongs to the release of QuickJS the engine is. Moving to QuickJS
// 2026-06-04 changed its format, so bytecode an older version compiled no
// longer loads, and so did the move to 2025-09-13 before it. Compile again
// after an upgrade.
//
// # Links
//
//   - QuickJS in C: https://bellard.org/quickjs
//   - ES2023: https://tc39.es/ecma262/2023/
package beastjs // import "github.com/liustack/beastjs"

import (
	"encoding/json"
	"time"
)

// Both kinds of JSON a Go program reads from javascript go through
// encoding/json as they are.
var (
	_ json.Marshaler = (*Object)(nil)
	_ json.Marshaler = (*Value)(nil)
)

// Unsupported is the Go value of a javascript value that has no Go form, such
// as a symbol.
type Unsupported struct{}

// String returns "unsupported Javascript type".
func (u Unsupported) String() string { return "unsupported Javascript type" }

// Undefined is the Go value of javascript's undefined. As an argument it is
// undefined again.
type Undefined struct{}

// String returns "undefined".
func (u Undefined) String() string { return "undefined" }

// Object is the Go value of a javascript object, array or function: the JSON
// that JSON.stringify made of it when it was converted. It is a copy of what
// the object held then, not the object, so two Objects of one object are not
// the same and comparing them tells nothing. A value JSON.stringify gives
// undefined for, such as a function, has the JSON text undefined, which is
// not JSON.
//
// The zero Object has no JSON at all: passed to javascript, as an argument
// or a result, it fails to parse.
type Object struct {
	json string
}

// String returns the JSON of o.
func (o *Object) String() string { return o.json }

// MarshalJSON returns the JSON of o. Its error is always nil.
func (o *Object) MarshalJSON() ([]byte, error) { return []byte(o.json), nil }

// Into decodes the JSON of o into v, as encoding/json.Unmarshal does.
func (o *Object) Into(v any) error { return json.Unmarshal([]byte(o.json), v) }

// Version returns the release of QuickJS the engine is, such as
// "2026-06-04".
func Version() string { return engineVersion }

// Strip says what the functions a VM compiles leave out (see [Options.Strip]):
// those of the Eval methods and Compile, and those of a script's own eval and
// new Function. The bytecode of [VM.Compile] keeps what it left out in every VM
// that loads it. Compiled on a VM of its own with both, a polyfill looks like a
// built-in function.
type Strip int

const (
	// StripSource leaves out the source text of each function, so that its
	// toString shows [native code].
	StripSource Strip = 1
	// StripDebug leaves out the file names and the line and column numbers,
	// so that a stack frame shows only the name of its function, and the
	// source text too.
	StripDebug Strip = 2
)

// The flags of JS_Eval for a script and for an ES module.
const (
	evalGlobal = 0
	evalModule = 1
)

// DefaultMemoryLimit is the memory limit of a new VM, in bytes, and
// DefaultTimeout its timeout (see [Options.MemoryLimit] and
// [Options.Timeout]): a script that allocates or runs without end stops
// there, whatever it catches.
const (
	DefaultMemoryLimit = 128 << 20
	DefaultTimeout     = 10 * time.Second
)

// defaultShapeCache is how many shapes a new VM keeps (see setShapeCache).
const defaultShapeCache = 2048

// defaultRegExpCache and defaultRegExpCacheBytes are how many compiled
// regexps a new VM keeps at most, and in how many bytes (see setRegExpCache).
const (
	defaultRegExpCache      = 512
	defaultRegExpCacheBytes = 1 << 20
)

// UndefinedValue is javascript's undefined as a [Value]. It belongs to no VM,
// so every VM takes it, it holds no reference, and freeing it does nothing.
// The zero Value is undefined too.
var UndefinedValue = Value{v: undefined}
