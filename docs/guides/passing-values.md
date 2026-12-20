---
summary: 'Which Go types become which JavaScript values and back in beastjs, how numbers, strings, structs, maps and BigInt convert, and who must free a Value'
description: 'See how Go and JavaScript values convert in beastjs: numbers, strings, structs, maps and BigInt, and how to keep a JavaScript object in Go.'
audience: app
order: 1
read_when:
  - Passing a struct, map, slice or number to JavaScript, or reading an object or array that JavaScript returned
  - A number from JavaScript comes back as a float64, or a large integer loses digits
  - A string with an emoji, invalid UTF-8 or a lone surrogate comes out as U+FFFD
  - Keeping a JavaScript object or function in Go and asking who has to call Free
---

# Pass values between Go and JavaScript

A script and your Go code trade values in two places: the result of `Eval` and `Call`, and the arguments you give to `Call` and to Go functions that scripts call. Most of the time you work with plain Go values and beastjs converts them for you. When you need to keep a JavaScript object alive in Go, you use a `Value`.

## From JavaScript to Go

`Eval`, `Call`, `Value.Get` and `Value.Any` turn a JavaScript value into a Go value:

```go
package main

import (
	"context"
	"fmt"
	"log"

	"github.com/liustack/beastjs"
)

func main() {
	vm, err := beastjs.NewVM(nil)
	if err != nil {
		log.Fatal(err)
	}
	defer vm.Close()

	for _, js := range []string{
		`null`, `undefined`, `true`, `42`, `1.5`, `'héllo'`, `10n ** 20n`,
		`({a: 1})`, `[1, 2, 3]`, `new Date(0)`, `new Map([[1, 2]])`, `Symbol('x')`, `() => 1`,
	} {
		v, err := vm.Eval(context.Background(), js)
		fmt.Printf("%-18s %-20T %v %v\n", js, v, v, err)
	}
}
```
```text
null               <nil>                <nil> <nil>
undefined          beastjs.Undefined    undefined <nil>
true               bool                 true <nil>
42                 float64              42 <nil>
1.5                float64              1.5 <nil>
'héllo'            string               héllo <nil>
10n ** 20n         *big.Int             100000000000000000000 <nil>
({a: 1})           *beastjs.Object      {"a":1} <nil>
[1, 2, 3]          *beastjs.Object      [1,2,3] <nil>
new Date(0)        *beastjs.Object      "1970-01-01T00:00:00.000Z" <nil>
new Map([[1, 2]])  *beastjs.Object      {} <nil>
Symbol('x')        beastjs.Unsupported  unsupported javascript type <nil>
() => 1            *beastjs.Object      undefined <nil>
```

| JavaScript | Go |
| --- | --- |
| `null` | `nil` |
| `undefined` | `beastjs.Undefined{}` |
| boolean | `bool` |
| number | `float64`, whole or not |
| string | `string` |
| `BigInt` | `*big.Int` |
| object, array, `Date` and the rest | `*beastjs.Object` |
| symbol | `beastjs.Unsupported{}` |

Three things to know:

- **Every number is a `float64`**, as `encoding/json` does it, so `32 / 2` is `float64(16)` and not an `int`. Convert it yourself, or read an object with `Into`, which fills integer fields.
- **An `*Object` is a copy, not the object.** It holds the JSON that `JSON.stringify` made of the object, at the moment it was converted. Read it with `Into(&v)`, `String()` or `MarshalJSON()`. Whatever JSON cannot say is lost: a `Map` is `{}`, and a function is `undefined`. To keep a function or a live object, use `EvalValue` (see [Keep a JavaScript value in Go](#keep-a-javascript-value-in-go)).
- **A cyclic object is an error**: `circular reference`, as in `JSON.stringify`.

## From Go to JavaScript

The arguments of `Call` and the value you give to `SetGlobal` become JavaScript values by their Go type:

```go
package main

import (
	"context"
	"fmt"
	"log"
	"math/big"

	"github.com/liustack/beastjs"
)

type User struct {
	Name string   `json:"name"`
	Age  int      `json:"age"`
	Tags []string `json:"tags"`
}

func main() {
	vm, err := beastjs.NewVM(nil)
	if err != nil {
		log.Fatal(err)
	}
	defer vm.Close()
	ctx := context.Background()

	_, err = vm.Eval(ctx, `function describe(x) {
  return typeof x + ' ' + (typeof x === 'bigint' ? String(x) : JSON.stringify(x))
}`)
	if err != nil {
		log.Fatal(err)
	}

	for _, arg := range []any{
		nil, true, 7, 2.5, "text", big.NewInt(1 << 40),
		[]int{1, 2}, map[string]int{"a": 1},
		User{"Ann", 30, []string{"go"}}, []byte("hi"), beastjs.Undefined{},
	} {
		out, err := vm.Call(ctx, "describe", arg)
		fmt.Printf("%-18T %v %v\n", arg, out, err)
	}

	// A Go value can also be put on the global object as it is.
	if err := vm.SetGlobal("user", User{"Bo", 5, nil}); err != nil {
		log.Fatal(err)
	}
	out, _ := vm.Eval(ctx, `user.name + ' is ' + user.age`)
	fmt.Println(out)
}
```
```text
<nil>              object null <nil>
bool               boolean true <nil>
int                number 7 <nil>
float64            number 2.5 <nil>
string             string "text" <nil>
*big.Int           bigint 1099511627776 <nil>
[]int              object [1,2] <nil>
map[string]int     object {"a":1} <nil>
main.User          object {"name":"Ann","age":30,"tags":["go"]} <nil>
[]uint8            string "aGk=" <nil>
beastjs.Undefined  undefined undefined <nil>
Bo is 5
```

| Go | JavaScript |
| --- | --- |
| `nil` | `null` |
| `beastjs.Undefined{}` | `undefined` |
| `bool` | boolean |
| `int`, `int64`, `uint`, `float64` and the other number types | number |
| `string` | string |
| `*big.Int` | `BigInt` (`nil` is `null`) |
| `beastjs.Value` | that value, as it is |
| `*beastjs.Builtin`, `func(beastjs.Args) (beastjs.Value, error)`, `beastjs.Async(f)` | a function (see [Call Go functions from JavaScript](calling-go-from-javascript.md)) |
| anything else: struct, map, slice, `[]byte`, `float32` | what `encoding/json` makes of it |

Because the last row goes through `encoding/json`, struct tags such as `json:"name"` work, a nil slice inside a struct is `null`, and `[]byte` becomes a base64 string (`"aGk="` above). An `error` has no exported fields, so it becomes `{}`: pass `err.Error()` instead.

An integer larger than 2^53 loses precision as a JavaScript number. Pass it as a `*big.Int` to get a `BigInt`, or as a string.

## Strings and UTF-8

A Go string is UTF-8 and a JavaScript string is a list of 16-bit units, so lengths differ and a few strings cannot cross as they are:

```go
package main

import (
	"context"
	"fmt"
	"log"

	"github.com/liustack/beastjs"
)

func main() {
	vm, err := beastjs.NewVM(nil)
	if err != nil {
		log.Fatal(err)
	}
	defer vm.Close()
	ctx := context.Background()

	// JavaScript counts UTF-16 units, Go counts bytes.
	if err := vm.SetGlobal("goLen", func(s string) int { return len(s) }); err != nil {
		log.Fatal(err)
	}
	n, _ := vm.Eval(ctx, `goLen('😀') + ' bytes in Go, ' + '😀'.length + ' units in JavaScript'`)
	fmt.Println(n)

	// A lone surrogate is not valid UTF-8, so Go gets U+FFFD.
	s, _ := vm.Eval(ctx, `'a\ud800b'`)
	fmt.Printf("%q\n", s)

	// Invalid UTF-8 from Go reads as U+FFFD, one for each bad byte.
	got, _ := vm.Call(ctx, "String", "bad\xffbyte")
	fmt.Printf("%q\n", got)
}
```
```text
4 bytes in Go, 2 units in JavaScript
"a�b"
"bad�byte"
```

- A Go string with invalid UTF-8 reaches JavaScript with `U+FFFD` for each bad byte.
- A JavaScript string with a lone surrogate (half of an emoji, say) reaches Go with `U+FFFD` in its place. A pair of surrogates is one character and crosses whole.
- A Go function that must keep lone surrogates exactly reads its argument with `Args.UTF16` or `Args.WTF8` instead of `Args.String`.

## Keep a JavaScript value in Go

Sometimes a copy is not enough: you want to call a function a script made, keep a callback, or read a property of a live object. `EvalValue`, `CallValue`, `GetValue`, `NewObject`, `GlobalObject` and the other methods that end in `Value`, or that make one, give you a `beastjs.Value`: a reference to a JavaScript value inside the VM.

```go
package main

import (
	"context"
	"fmt"
	"log"

	"github.com/liustack/beastjs"
)

func main() {
	vm, err := beastjs.NewVM(nil)
	if err != nil {
		log.Fatal(err)
	}
	defer vm.Close()
	ctx := context.Background()

	// A method that ends in Value hands you a Value. It is yours to Free.
	cart, err := vm.EvalValue(ctx, `({count: 3, items: ['tea', 'milk'], total() { return this.count * 2 }})`)
	if err != nil {
		log.Fatal(err)
	}
	defer cart.Free()

	count, _ := cart.Get("count")
	fmt.Println(count)

	if err := cart.Set("count", 5); err != nil {
		log.Fatal(err)
	}

	// Get a method as a Value and call it with the object as this.
	totalFn, _ := cart.GetValue("total")
	defer totalFn.Free()
	out, err := totalFn.Call(ctx, cart)
	fmt.Println(out, err)

	// JavaScript hands Go a callback, and Go keeps a Dup to call it later.
	var callbacks []beastjs.Value
	err = vm.SetGlobal("onEvent", func(a beastjs.Args) (beastjs.Value, error) {
		callbacks = append(callbacks, a.Value(0).Dup())
		return beastjs.Value{}, nil
	})
	if err != nil {
		log.Fatal(err)
	}
	if _, err := vm.Eval(ctx, `onEvent((name) => 'hello ' + name)`); err != nil {
		log.Fatal(err)
	}
	for _, cb := range callbacks {
		out, err := cb.Call(ctx, beastjs.Value{}, "gopher")
		fmt.Println(out, err)
		cb.Free()
	}
}
```
```text
3
10 <nil>
hello gopher <nil>
```

A `Value` has one ownership rule: **ownership moves only with a return.**

- A `Value` a method returns to you is yours. Call `Free` once when you are done, usually with `defer`. `Free` makes the variable the zero `Value`, so freeing twice or on an error path is safe.
- A `Value` you pass to a method is borrowed. The method does not free it and you still own it.
- A `Value` that JavaScript hands to your Go function is borrowed too, and is good only until the function returns. To keep it longer, keep its `Dup`, as the callback above does, and free the `Dup` when you are done.
- A `Value` your Go function returns goes to JavaScript. Return a `Dup` of an argument, never the argument itself.
- A copy made by assignment is not a new reference. Two goroutines that each free the same variable free it twice, so hand one a `Dup`.
- `Close` frees every `Value` of the VM that is left, so one you keep for the life of the VM needs no `Free`. Do not use a `Value` after `Close`.

The zero `Value{}` is `undefined`. It belongs to no VM, so any VM accepts it and freeing it does nothing.

`Value.Get(name)` and `Value.Set(name, x)` read and write a property as JavaScript does, with getters, setters and proxies running. A failed write, such as one to a frozen object, is a `TypeError`. `Value.Call(ctx, this, args...)` calls a function value, with `this` as you give it (the zero `Value` for none).
