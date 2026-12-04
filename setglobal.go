// Copyright (c) 2026 The liustack/beastjs Authors.
// SPDX-License-Identifier: MIT
// Use of this source code is governed by the MIT license in LICENSE at the
// root of this repository.

package beastjs // import "github.com/liustack/beastjs"

// SetGlobal, the one way to put a Go function or value on the global object.

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
)

// AsyncFunc is a Go function that [Async] marks for [VM.SetGlobal]: each call
// from javascript runs it on a goroutine of its own and returns a promise.
type AsyncFunc struct{ f any }

// Async marks f, a func(ctx context.Context, args...) (R, error) or a
// func(ctx context.Context, args...) error, for [VM.SetGlobal]: each call
// from javascript runs f on a goroutine of its own, and returns a promise
// that [VM.Await] settles with what f returns. SetGlobal returns the error
// of an f of another type.
//
// Each argument converts to the type of its parameter, as for a Go function
// of SetGlobal, during the call from javascript, on the goroutine that runs
// the VM, before f starts: f gets Go values and never the VM. A parameter or
// a result of type [Value] is an error. The result converts as the result of
// a Go function of SetGlobal does, inside Await, under the memory limit of
// the VM. A non-nil error rejects the promise with an Error, made as a
// [Builtin] makes it: an [*Error] by its Name, any other error a TypeError
// with the text of Error. An argument that does not convert, and too few or
// too many arguments, also reject it: the call itself throws nothing.
//
// ctx is canceled when f returns, when the VM closes, and when a stop (the
// timeout, the context of the call, an Await included, or running out of
// memory) ends a call into the VM: a stop drops every call in flight, and
// what f returns after it, or after Close, is dropped, a panic too, and its
// promise stays pending. A dropped call keeps its place among the 1,024, and
// its charge, until f returns. A call that ends with no stop leaves the
// calls in flight, for the next Await, of whatever goroutine uses the VM
// then: a VM goes back to a pool with its calls in flight unless the
// program closes it. ctx comes from context.Background() and not from the
// context of the call that started f, so its values do not reach f: pass
// what f needs as arguments.
//
// f must not use the VM, its Values included: it runs while the goroutine of
// the VM runs other calls. A use while Await waits panics as a call of
// another goroutine does, and the panic goes on from Await. A panic of f
// rejects its promise with an InternalError and goes on from the Await that
// applies it, as the panic of a Go function of SetGlobal goes on from the
// call into javascript.
//
// A VM runs at most 1,024 calls at once: past that, a call is rejected with a
// RangeError. A call in flight counts toward the memory limit of the VM, until
// Await applies it: 8 KiB, and for each argument its size in Go and the bytes
// of its string, JSON or BigInt, charged as it converts. The engine has that
// much less room meanwhile, and an argument that does not fit ends the script
// as out of memory before the next one converts.
//
// The length of the function is the number of parameters of f after ctx, a
// variadic one left out. By itself it gives javascript nothing outside the
// VM: javascript reaches only what f does.
func Async(f any) AsyncFunc { return AsyncFunc{f} }

// SetGlobal defines the property name of the global object as v: writable,
// configurable and not enumerable, as the built-ins are. v is one of:
//
//   - A *[Builtin], or a func([Args]) ([Value], error), also of a type of its
//     own: a function that converts nothing, as described for Builtin. A
//     func(Args) (Value, error) belongs to the VM, as any function of
//     SetGlobal does, and takes no place among the Builtins of the process:
//     a program that makes one for each VM, with the state of that VM in its
//     closure, gives it here.
//   - [Async](f): f runs on a goroutine of its own, and javascript gets a
//     promise.
//   - Any other Go function: each argument converts to the type of its
//     parameter, the results convert back, and a non-nil error as the last
//     result is thrown, as a Builtin throws it, with the other results left
//     out. No result is undefined, one result is its value, and several are
//     an array of them.
//   - A [Value]: the value itself, which SetGlobal borrows: the caller still
//     owns it.
//   - Any other Go value: converted as an argument of [VM.Call] is.
//
// An argument of a Go function converts to the type of its parameter, as
// encoding/json puts a value in a field of that type. A number goes to an
// integer type when it is an integer in the range of the type, to float64
// whatever it is, to float32 when it is in its range, and to an interface,
// such as any, as a float64, however the engine keeps it: a func(n int) takes
// 16 and 0.5 * 32 alike. Any other value converts as [VM.Eval] converts it:
// a string to a string, an object to an *Object, null to the nil of a
// parameter that has one. A parameter of type [Value] gets the argument
// itself, valid only during the call: to keep it, such as a resolve to call
// later, keep a Dup. An argument that does not convert to its parameter, such
// as 1.5 or "16" for an int, or a call with too few or too many arguments,
// throws a TypeError that names the function, and for a number also the
// argument and its value. A function's length is the number of its
// parameters, a variadic one left out.
//
// The results of a Go function convert:
//
//   - nil, a nil pointer, interface or map is null, a nil slice [].
//     UndefinedValue and the zero Value are undefined, and so is [Undefined].
//   - A bool, an integer, a float and a string become their javascript
//     value. *big.Int is a BigInt. *Object is its JSON parsed.
//   - A slice is an array. A map with string or integer keys is an object of
//     own data properties, in the order of the keys as strings.
//   - A struct converts through encoding/json, and a value whose type has an
//     Error method is the string of Error. A String method changes nothing.
//   - A Value of the VM in a result is handed to the call: the result, an
//     element of a slice or an array, a key or a value of a map and the
//     target of a pointer each hand over one reference, which the call frees
//     when it is done, whether the conversion succeeds, fails or panics, and
//     when the function returns an error. A copy of a Value is no new
//     reference, only a Dup is, and a slice, map or pointer the results reach
//     twice is still one. So a Go function that returns one of its Value
//     arguments returns its Dup. The Values inside a struct or a value with
//     an Error method stay the caller's.
//
// A result that fails to convert throws a TypeError, as do a Value of
// another VM in a result and a result that contains itself, such as a slice
// that is its own element. The results are looked at, for the Values they
// hold, a cycle and a Value of another VM, before the conversion runs any
// code of the program, such as an Error or a MarshalJSON method, which then
// cannot change which references are taken and freed.
//
// A long string argument or result, and a result of many elements or
// properties, stops converting once the context of the call ends, at the
// timeout or an uncatchable error of the call, which then ends with that
// error. The bytes of the strings, JSON and BigInts of the arguments count
// toward the memory limit of the VM as they convert: when those converted so
// far do not fit in the room left, the script ends as out of memory before
// the next one converts. One argument alone needs no room. A panic of a Go
// function goes on in the Go code that called javascript.
//
// SetGlobal replaces a configurable property, one a script or an earlier
// SetGlobal set or a built-in such as Array. A property that is not
// configurable, such as undefined, NaN, Infinity or a var or function of a
// script, is kept, and SetGlobal returns an error, as it does when the global
// object is not extensible. The function a property held before is freed
// once nothing else refers to it.
//
// A let, const or class at the top level of a script shadows a global of the
// same name: SetGlobal still sets the property, but scripts see the binding,
// and only globalThis.name reaches the property.
//
// name is the name javascript sees: invalid UTF-8 in it is U+FFFD a byte, so
// two Go strings can name one property. An empty name and a NUL byte are
// errors. A Go function is named name, and a Builtin keeps its own name. A
// VM holds about a billion Go functions at a time at most.
//
// A Go function other than a func(Args) (Value, error) and a Builtin
// converts each argument and result by reflection: a function called often
// is better as one of those two, which cost far less.
func (m *VM) SetGlobal(name string, v any) (err error) {
	jsName, err := globalName(name)
	if err != nil {
		return err
	}
	if err = m.enter(); err != nil {
		return err
	}
	defer m.leave(&err)
	var f jsValue
	if t := reflect.TypeOf(v); t != nil && t.Kind() == reflect.Func && !t.ConvertibleTo(directType) {
		f, err = m.reflectFunction(jsName, v)
	} else {
		// A func(Args) (Value, error), of a type of its own too, an
		// AsyncFunc and every value.
		f, err = m.jsArg(v, jsName)
	}
	if err != nil {
		return fmt.Errorf("beastjs: SetGlobal %s: %w", name, err)
	}
	if err := m.defineGlobal(jsName, f); err != nil {
		return fmt.Errorf("beastjs: SetGlobal %s: %w", name, err)
	}
	return nil
}

// globalName is name as javascript sees it, valid UTF-8, or the error of an
// empty name or one with a NUL byte.
func globalName(name string) (string, error) {
	if name == "" {
		return "", errors.New("beastjs: the name of a global cannot be empty")
	}
	jsName := validUTF8(name)
	if strings.IndexByte(jsName, 0) >= 0 {
		return "", fmt.Errorf("beastjs: the name of a global cannot contain a NUL byte: %q", name)
	}
	return jsName, nil
}

// reflectFunction returns a new function object named name that calls f, a
// Go function, converting its arguments and results (callGoFunc).
func (m *VM) reflectFunction(name string, f any) (jsValue, error) {
	if reflect.ValueOf(f).IsNil() {
		return exception, errors.New("a nil function")
	}
	info, length := newGoFunc(name, f)
	return m.keptFunction(name, info, length)
}

// directFunction returns a new function object named name that calls fn
// with its Args, as a Builtin is called (callDirect).
func (m *VM) directFunction(name string, fn func(Args) (Value, error)) (jsValue, error) {
	if fn == nil {
		return exception, errors.New("a nil func(Args) (Value, error)")
	}
	return m.keptFunction(name, &goFunc{name: name, direct: fn}, 0)
}

// asyncFunction returns a new function object named name that runs f on a
// goroutine of its own (callAsync).
func (m *VM) asyncFunction(name string, f any) (jsValue, error) {
	if fv := reflect.ValueOf(f); fv.Kind() != reflect.Func || fv.IsNil() {
		return exception, fmt.Errorf("Async of %T, not a function", f)
	}
	info, length, err := newAsyncFunc(name, f)
	if err != nil {
		return exception, err
	}
	m.startAsyncState()
	return m.keptFunction(name, info, length)
}

// keptFunction returns a new function object named name, of length length,
// that calls info, which m keeps under a handle until the engine frees the
// function.
func (m *VM) keptFunction(name string, info *goFunc, length int32) (jsValue, error) {
	id, err := m.keepFunc(info)
	if err != nil {
		return exception, err
	}
	return m.newGoFunction(name, id, length)
}

// startAsyncState gives m the state its async functions share with the
// goroutines of their calls, once.
func (m *VM) startAsyncState() {
	if m.intr.async.Load() == nil {
		ctx, cancel := context.WithCancel(context.Background())
		m.intr.async.Store(&asyncState{ctx: ctx, cancel: cancel, wake: make(chan struct{}, 1)})
	}
}

// callDirect calls fn of info, a func(Args) (Value, error), as callBuiltin
// calls a Builtin.
func (m *VM) callDirect(info *goFunc, this jsValue, argc int32, argv uintptr) jsValue {
	v, err := info.direct(Args{vm: m, this: this, argv: argv, argc: int(argc)})
	if err != nil || m.foreign(v) {
		return m.builtinFailed(info.name, v, err)
	}
	return v.jsValue()
}
