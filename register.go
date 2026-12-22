// Copyright (c) 2026 The liustack/beastjs Authors.
// SPDX-License-Identifier: MIT
// Use of this source code is governed by the MIT license in LICENSE at the
// root of this repository.

package beastjs // import "github.com/liustack/beastjs"

// Go functions that javascript calls through reflection: those of SetGlobal
// and Async.

import (
	"fmt"
	"math"
	"math/big"
	"reflect"
	"strconv"
)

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
	// errOut is set when a non-nil error as the last result is thrown, not
	// converted. refs is set when a result can hold a Value, so that a call
	// takes the snapshot of its results. async is set for an async function:
	// the first parameter is the context.Context of the call, not an
	// argument, and in has the parameters after it.
	errOut, refs, async bool
	nout                int
	// direct is set for a func(Args) (Value, error), which gets the
	// arguments as they are, as a Builtin does: fn and the fields above are
	// not used then.
	direct func(Args) (Value, error)
}

// newGoFunc returns the goFunc of f, a non-nil function, for SetGlobal, and
// the length of its function: the number of parameters, a variadic one left
// out. A last result of type error is thrown when it is not nil.
func newGoFunc(name string, f any) (*goFunc, int32) {
	fv := reflect.ValueOf(f)
	ft := fv.Type()
	info := &goFunc{name: name, fn: fv, nout: ft.NumOut()}
	n := ft.NumIn()
	info.in = make([]reflect.Type, n)
	for i := range n {
		info.in[i] = ft.In(i)
	}
	info.min, info.max = n, n
	if ft.IsVariadic() {
		info.rest = info.in[n-1].Elem()
		info.in = info.in[:n-1]
		info.min--
		info.max = -1
	}
	info.errOut = info.nout > 0 && ft.Out(info.nout-1) == errorType
	for i := range info.nout {
		if info.errOut && i == info.nout-1 {
			continue
		}
		if holdsRefs(ft.Out(i)) {
			info.refs = true
		}
	}
	return info, int32(len(info.in))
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
// holds in Go beyond its size as a value (argData). An object or an array
// that goes to a struct, a map, a slice or an array (takesJSON) counts as
// the bytes of its JSON. It is false, with the TypeError thrown, when it
// does not convert.
func (m *VM) goArg(info *goFunc, i int, x jsValue) (reflect.Value, int64, bool) {
	t := info.paramType(i)
	switch tag(x) {
	case tagInt:
		if a, ok, done := m.numberArg(info, i, t, float64(jsvToInt32(x))); done {
			return a, 0, ok
		}
	case tagFloat64:
		if a, ok, done := m.numberArg(info, i, t, jsvToFloat64(x)); done {
			return a, 0, ok
		}
	}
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
	if a.Type().AssignableTo(t) {
		return a, argData(g), true
	}
	if o, ok := g.(*Object); ok && takesJSON(t) {
		p := reflect.New(t)
		if err := o.Into(p.Interface()); err != nil {
			m.throwType(fmt.Sprintf("calling %s: cannot convert argument %d to %v: %v", info.name, i+1, t, err))
			return reflect.Value{}, 0, false
		}
		return p.Elem(), argData(g), true
	}
	m.throwType(fmt.Sprintf("calling %s: cannot assign %v to %v", info.name, a.Type(), t))
	return reflect.Value{}, 0, false
}

// takesJSON reports whether a parameter of type t takes an object or an
// array as [Object.Into] puts it there: a struct, a map, a slice or an
// array, or a pointer to one.
func takesJSON(t reflect.Type) bool {
	if t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	switch t.Kind() {
	case reflect.Struct, reflect.Map, reflect.Slice, reflect.Array:
		return true
	}
	return false
}

// The types an argument that is a number converts to without a new value.
var (
	intType     = reflect.TypeFor[int]()
	float64Type = reflect.TypeFor[float64]()
)

// numberArg converts f, argument i of a call of info that is a number, to t,
// the type of its parameter, as encoding/json puts a number in a field of
// that type: an integer type takes an integer in its range, a float type any
// number, float32 one in its range, and an interface that a float64 fits the
// float64. done is false for any other type, which takes no number: the
// caller then says so. ok is false, with the TypeError thrown, for a number
// that does not fit t.
func (m *VM) numberArg(info *goFunc, i int, t reflect.Type, f float64) (a reflect.Value, ok, done bool) {
	switch k := t.Kind(); k {
	case reflect.Float64:
		if t == float64Type {
			return reflect.ValueOf(f), true, true
		}
		a = reflect.New(t).Elem()
		a.SetFloat(f)
		return a, true, true
	case reflect.Float32:
		if !math.IsInf(f, 0) && math.Abs(f) > math.MaxFloat32 {
			break
		}
		a = reflect.New(t).Elem()
		a.SetFloat(f)
		return a, true, true
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		// 2^63 is the first float64 past an int64.
		if f != math.Trunc(f) || f < -(1<<63) || f >= 1<<63 {
			break
		}
		n := int64(f)
		if t == intType {
			return reflect.ValueOf(int(n)), true, true
		}
		a = reflect.New(t).Elem()
		if a.OverflowInt(n) {
			break
		}
		a.SetInt(n)
		return a, true, true
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		if f != math.Trunc(f) || f < 0 || f >= 1<<64 {
			break
		}
		n := uint64(f)
		a = reflect.New(t).Elem()
		if a.OverflowUint(n) {
			break
		}
		a.SetUint(n)
		return a, true, true
	case reflect.Interface:
		if !float64Type.AssignableTo(t) {
			return a, false, false
		}
		// smallNumbers holds it boxed already, so the parameter takes it with
		// no allocation.
		if f >= 0 && f < float64(len(smallNumbers)) && f == math.Trunc(f) && !math.Signbit(f) {
			return reflect.ValueOf(smallNumbers[int(f)]), true, true
		}
		return reflect.ValueOf(f), true, true
	default:
		return a, false, false
	}
	m.throwType(fmt.Sprintf("calling %s: cannot convert argument %d, %s, to %v", info.name, i+1, strconv.FormatFloat(f, 'g', -1, 64), t))
	return reflect.Value{}, false, true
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
	args := make([]reflect.Value, n)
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
	for i := range n {
		x := valueAt(argv + uintptr(i)*sizeofJsValue)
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
