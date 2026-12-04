// Copyright (c) 2026 The liustack/beastjs Authors.
// SPDX-License-Identifier: MIT
// Use of this source code is governed by the MIT license in LICENSE at the
// root of this repository.

package beastjs // import "github.com/liustack/beastjs"

// Go functions that javascript calls through reflection: RegisterFunc,
// RegisterHostFunc and the handlers of Then.

import (
	"errors"
	"fmt"
	"math/big"
	"reflect"
	"strings"
)

// RegisterFunc makes the Go function f a function of the global object named
// name, which javascript calls.
//
// f is any Go function: a function, a closure, a method expression or a
// method value, with any number of parameters, variadic or not. With
// wantThis, its first parameter gets the this of the call, which may be null
// or undefined: it is not replaced by the global object.
//
// Each argument is converted to the type of its parameter, as [VM.Eval]
// converts a value: a number that is int32 is an int, other numbers float64,
// an object an *Object, null a nil of a parameter that takes one. A parameter
// of type [Value] gets the argument itself, valid only during the call: to
// keep it, such as a resolve to call later, keep a Dup. An argument that
// does not convert to its parameter, or a call with too few or too many
// arguments, throws a TypeError.
//
// The result becomes a javascript value; several results become an array of
// them. A nil error is null, and a non-nil one the string of its Error:
// RegisterFunc throws nothing for an error. A result that fails to convert
// throws a TypeError, as do a Value of another VM in a result and a result
// that contains itself, such as a slice that is its own element. How the
// results convert:
//
//   - nil, a nil pointer, interface or map is null, a nil slice [].
//     UndefinedValue and the zero Value are undefined, and so is [Undefined].
//   - A bool, an integer, a float and a string become their javascript
//     value, an integer outside int32 a float. *big.Int is a BigInt.
//     *Object is its JSON parsed.
//   - A slice is an array. A map with string or integer keys is an object of
//     own data properties, in the order of the keys as strings.
//   - A struct converts through encoding/json, and a value whose type has an
//     Error method is the string of Error. A String method changes nothing.
//   - A Value of the VM in a result is handed to the call: the result, an
//     element of a slice or an array, a key or a value of a map and the
//     target of a pointer each hand over one reference, which the call frees
//     when it is done, whether the conversion succeeds, fails or panics. A
//     copy of a Value is no new reference, only a Dup is, and a slice, map or
//     pointer the results reach twice is still one. So a Go function that
//     returns one of its Value arguments returns its Dup. The Values inside a
//     struct or a value with an Error method stay the caller's.
//
// The results are looked at, for the Values they hold, a cycle and a Value of
// another VM, before the conversion runs any code of the program, such as an
// Error or a MarshalJSON method, which then cannot change which references
// are taken and freed. Results whose types can hold no Value are not looked
// at first: they are read as they convert.
//
// A long string argument or result, and a result of many elements or
// properties, stops converting once the context of the call ends, at the eval timeout or an
// uncatchable error of the call, which then ends with that error. The bytes
// of the strings, JSON and BigInts of the arguments count toward the memory
// limit of the VM as they convert: when those converted so far do not fit in
// the room left, the script ends as out of memory before the next one
// converts. One argument alone needs no room.
//
// The function becomes the property name of the global object, writable and
// configurable, not enumerable. It replaces a configurable property, one a
// script set or a built-in such as Array. A property that is not
// configurable, such as undefined, NaN, Infinity or a var or function of a
// script, is kept, and RegisterFunc returns an error, as it does when the
// global object is not extensible. The length of the function is the number
// of parameters of f less one, and at least 0.
//
// name is the name javascript sees: invalid UTF-8 in it is U+FFFD a byte, so
// two Go strings can name one function. A NUL byte is an error. name should
// be an identifier: it is not checked yet, and may be later. A name is
// registered once per VM, even after a script deleted or replaced its
// function. A VM holds about a billion Go functions at a time at most.
//
// For a host object prefer [VM.RegisterHostFunc]. A function called often,
// or one that is to look like a built-in, is better as a [Builtin], which
// converts nothing and uses no reflection, and costs far less.
func (m *VM) RegisterFunc(name string, f any, wantThis bool) error {
	defer m.unclaim(m.holdOpen())
	if err := m.usable(); err != nil {
		return err
	}
	return m.register(name, f, wantThis, false)
}

// RegisterHostFunc makes fn a function of the global object named name, which
// javascript calls. Each argument of the call is converted to a Go value, as
// [VM.Eval] converts a value, into the slice fn gets. The value fn returns is
// converted back, by the rules of the results of [VM.RegisterFunc], Values
// and their references too. A non-nil error is thrown as a TypeError with the
// text of the error, and the value is not converted: the references it holds
// are freed before the Error method of the error runs. Unlike RegisterFunc,
// which makes the array [value, error] of the two, fn returns one value or
// throws. name is as for RegisterFunc.
//
// Each call converts every argument by reflection: a function called often
// is better as a [Builtin].
func (m *VM) RegisterHostFunc(name string, fn HostFunc) error {
	defer m.unclaim(m.holdOpen())
	if err := m.usable(); err != nil {
		return err
	}
	if fn == nil {
		return fmt.Errorf("host func %q cannot be nil", name)
	}
	return m.register(name, func(args ...any) (any, error) { return fn(args) }, false, true)
}

// goFunc is a Go function that javascript calls, with what its calls need to
// know of its type.
type goFunc struct {
	// name is the name the function was registered under in Go, for the
	// errors of its calls and its panics.
	name string
	fn   reflect.Value
	// in are the types of the parameters, without a variadic one, whose
	// elements are of type rest.
	in   []reflect.Type
	rest reflect.Type
	// min and max are the fewest and the most arguments of a call, max -1
	// for no limit.
	min, max int
	// wantThis gives the first parameter the this of the call. host is set
	// for RegisterHostFunc. errOut is set when a non-nil error as the last
	// result is thrown, not converted. refs is set when a result can hold a
	// Value, so that a call takes the snapshot of its results. async is set
	// for an async function: the first parameter is the context.Context of
	// the call, not an argument, and in has the parameters after it.
	wantThis, host, errOut, refs, async bool
	nout                                int
	// direct is set for a func(Args) (Value, error), which gets the
	// arguments as they are, as a Builtin does: fn and the fields above are
	// not used then.
	direct func(Args) (Value, error)
}

// register makes the Go function f a global function of m named name, a
// host function when host is set.
func (m *VM) register(name string, f any, wantThis, host bool) error {
	return m.registerFunc(name, f, func() (*goFunc, int32, error) { return newGoFunc(name, f, wantThis, host, false) })
}

// registerFunc makes the Go function f a global function of m named name.
// info makes the goFunc of f and the length of its function once name is
// known to be free.
func (m *VM) registerFunc(name string, f any, info func() (*goFunc, int32, error)) error {
	if name == "" {
		return errors.New("func name cannot be empty")
	}
	jsName := validUTF8(name)
	if strings.IndexByte(jsName, 0) >= 0 {
		return fmt.Errorf("func name cannot contain a NUL byte: %q", name)
	}
	if _, ok := m.registered[jsName]; ok {
		return fmt.Errorf("func already registered: %s", name)
	}
	fv := reflect.ValueOf(f)
	if fv.Kind() != reflect.Func || fv.IsNil() {
		return fmt.Errorf("%s is not a function", name)
	}
	fi, length, err := info()
	if err != nil {
		return err
	}
	id, err := m.keepFunc(fi)
	if err != nil {
		return err
	}
	if err := m.defineGoFunc(jsName, id, length); err != nil {
		return fmt.Errorf("cannot register func %s: %w", name, err)
	}
	if m.registered == nil {
		m.registered = map[string]int32{}
	}
	m.registered[jsName] = id
	return nil
}

// newGoFunc returns the goFunc of f, a function, for RegisterFunc,
// RegisterHostFunc and SetGlobal, and the length of its function. With
// throws, a last result of type error is thrown when it is not nil, and the
// length is the number of parameters, a variadic one left out.
func newGoFunc(name string, f any, wantThis, host, throws bool) (*goFunc, int32, error) {
	fv := reflect.ValueOf(f)
	ft := fv.Type()
	if wantThis && ft.NumIn() == 0 {
		return nil, 0, errors.New("'wantThis' is true but 'f' has zero parameters")
	}

	info := &goFunc{name: name, fn: fv, wantThis: wantThis, host: host, nout: ft.NumOut()}
	n := ft.NumIn()
	info.in = make([]reflect.Type, n)
	for i := range n {
		info.in[i] = ft.In(i)
	}
	info.min, info.max = n, n
	if wantThis {
		info.min--
		info.max--
	}
	if ft.IsVariadic() {
		info.rest = info.in[n-1].Elem()
		info.in = info.in[:n-1]
		info.min--
		info.max = -1
	}
	info.errOut = host || throws && info.nout > 0 && ft.Out(info.nout-1) == errorType
	for i := range info.nout {
		if info.errOut && i == info.nout-1 {
			continue
		}
		if holdsRefs(ft.Out(i)) {
			info.refs = true
		}
	}
	if throws {
		return info, int32(len(info.in)), nil
	}
	return info, int32(max(n-1, 0)), nil
}

// defineGoFunc defines the global function name, of length length, that
// calls the Go function m keeps under handle.
func (m *VM) defineGoFunc(name string, handle, length int32) error {
	f, err := m.newGoFunction(name, handle, length)
	if err != nil {
		return err
	}
	if err := m.defineGlobal(name, f); err != nil {
		m.goFuncFreed(handle)
		return err
	}
	return nil
}

// defineGlobal defines the property name of the global object as f, as
// Object.defineProperty does: writable, configurable and not enumerable. It
// takes f, whether it succeeds or not. name is valid UTF-8 with no NUL byte
// (globalName).
func (m *VM) defineGlobal(name string, f jsValue) error {
	atom, err := m.jsNewAtom(name)
	if err != nil {
		m.jsFreeValue(f)
		return err
	}
	if atom == atomNull {
		m.jsFreeValue(f)
		return m.errFromException()
	}
	defer m.jsFreeAtom(atom)
	g := m.jsGetGlobalObject()
	defer m.jsFreeValue(g)
	// It takes f, also when it fails.
	if m.jsDefinePropertyValue(g, atom, f, propWritable|propConfigurable|propThrow) < 0 {
		return m.errFromException()
	}
	return nil
}

// callbackFunc is the goFunc of fn, a handler of Then named name: one
// argument, a Value valid during the call, and no result.
func callbackFunc(m *VM, name string, fn func(Value)) *goFunc {
	return &goFunc{name: name, fn: reflect.ValueOf(fn), in: []reflect.Type{rvt}, min: 1, max: 1}
}

// throwType throws a TypeError of msg and returns the exception.
func (m *VM) throwType(msg string) jsValue {
	return m.jsThrowError(errorKindType, msg)
}

// paramType is the type of the parameter that argument i of a call, counting
// this, goes to.
func (info *goFunc) paramType(i int) reflect.Type {
	if i < len(info.in) {
		return info.in[i]
	}
	return info.rest
}

// nilable reports whether a value of type t can be nil.
func nilable(t reflect.Type) bool {
	switch t.Kind() {
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Pointer, reflect.Slice, reflect.UnsafePointer:
		return true
	}
	return false
}

// argCount checks that a call of info passes n arguments, and else throws
// the TypeError and is false with it.
func (info *goFunc) argCount(m *VM, n int) (jsValue, bool) {
	if n < info.min {
		return m.throwType("not enough arguments in call to " + info.name), false
	}
	if info.max >= 0 && n > info.max {
		return m.throwType("too many arguments in call to " + info.name), false
	}
	return undefined, true
}

// goArg converts x, argument i of a call of info counting this, to the type
// of its parameter, which is not Value, and returns with it the bytes it
// holds in Go beyond its size as a value (argData). It is false, with the
// TypeError thrown, when it does not convert.
func (m *VM) goArg(info *goFunc, i int, x jsValue) (reflect.Value, int64, bool) {
	t := info.paramType(i)
	g, err := m.value(x, false)
	if err != nil {
		m.throwType(fmt.Sprintf("calling %s: argument conversion error: %v", info.name, err))
		return reflect.Value{}, 0, false
	}
	if g == nil {
		if !nilable(t) {
			m.throwType(fmt.Sprintf("calling %s: cannot assign null to %v", info.name, t))
			return reflect.Value{}, 0, false
		}
		return reflect.Zero(t), 0, true
	}
	a := reflect.ValueOf(g)
	if !a.Type().AssignableTo(t) {
		m.throwType(fmt.Sprintf("calling %s: cannot assign %v to %v", info.name, a.Type(), t))
		return reflect.Value{}, 0, false
	}
	return a, argData(g), true
}

// argData is the bytes g, an argument converted, holds in Go beyond its size
// as a value: those of a string, of the JSON of an *Object and of a BigInt.
// The other values an argument converts to hold nothing more.
func argData(g any) int64 {
	switch x := g.(type) {
	case string:
		return int64(len(x))
	case *Object:
		if x != nil {
			return int64(len(x.json))
		}
	case *big.Int:
		if x != nil {
			return int64(len(x.Bits())) * 8
		}
	}
	return 0
}

// roomFor is false, with out of memory pending, when n bytes that Go holds
// for m do not fit in the room its memory limit leaves.
func (m *VM) roomFor(n int64) bool {
	if room := m.goRoom(); room >= 0 && n > room {
		m.goOutOfMemory()
		return false
	}
	return true
}

// argFloor is the bytes the arguments of a call of a Go function may hold in
// Go before the room of the VM is looked at, as the next one converts. A
// look is a call into the engine (JS_GetMemorySize), which a call with
// short arguments then never makes.
const argFloor = 64 << 10

// callGoFunc calls the Go function of info with the argc arguments at argv,
// in the memory of the engine, and this, and returns its result or the
// exception it threw.
func (m *VM) callGoFunc(info *goFunc, this jsValue, argc int32, argv uintptr) jsValue {
	n := int(argc)
	if exc, ok := info.argCount(m, n); !ok {
		return exc
	}
	k := n
	if info.wantThis {
		k++
	}
	args := make([]reflect.Value, k)
	// The Dups that the parameters of type Value get, freed when the call is
	// done.
	var buf [4]jsValue
	held := buf[:0]
	defer func() { m.freeAll(held) }()
	// The bytes of the arguments converted so far, which must fit in the
	// room left before the next one converts, once past argFloor. The first
	// needs no room: it is read where the engine keeps it, as
	// TestHostFuncArgumentOutOfMemory wants.
	var data int64
	for i := range k {
		x := this
		if info.wantThis {
			if i > 0 {
				x = valueAt(argv + uintptr(i-1)*sizeofJsValue)
			}
		} else {
			x = valueAt(argv + uintptr(i)*sizeofJsValue)
		}
		if info.paramType(i) == rvt {
			d := dupValue(x)
			held = append(held, d)
			args[i] = reflect.ValueOf(Value{vm: m, v: d})
			continue
		}
		if data > argFloor && !m.roomFor(data) {
			return exception
		}
		a, d, ok := m.goArg(info, i, x)
		if !ok {
			return exception
		}
		args[i] = a
		data += d
	}

	out := info.fn.Call(args)
	if info.errOut {
		e := out[len(out)-1]
		out = out[:len(out)-1]
		if !e.IsNil() {
			if info.refs {
				// Before Error, which may panic: the references go first.
				m.dropResults(out)
			}
			if info.host {
				return m.throwType(e.Interface().(error).Error())
			}
			return m.throw(e.Interface().(error))
		}
	}

	var r jsValue
	var err error
	switch len(out) {
	case 0:
		return undefined
	case 1:
		if r, err = m.oneResult(info, out); err != nil {
			if info.host {
				return m.throwType(fmt.Sprintf("callback %s: %v", info.name, err))
			}
			return m.throwType(fmt.Sprintf("cannot convert value: %v", err))
		}
	default:
		if info.refs {
			r, err = m.convertResults(out, true)
		} else {
			r, err = m.jsArray(len(out), func(i int) reflect.Value { return out[i] })
		}
		if err != nil {
			return m.throwType(fmt.Sprintf("callback %s: %v", info.name, err))
		}
	}
	return r
}

// oneResult converts out, the one result of a call of info, or the value of
// a host function.
func (m *VM) oneResult(info *goFunc, out []reflect.Value) (jsValue, error) {
	if info.refs {
		return m.convertResults(out, false)
	}
	return m.jsValue(out[0])
}
