---
summary: 'How to let a script call Go: SetGlobal with ordinary Go functions, the fast Builtin form, how arguments, results, errors and panics cross, and how to give scripts a console'
description: 'Call Go functions from JavaScript in beastjs: give scripts a function with SetGlobal, return values and errors, write a fast Builtin, and add a console.'
audience: app
order: 2
read_when:
  - Letting JavaScript call a Go function, such as a database lookup, a logger or a helper
  - A script gets a TypeError that says cannot convert argument, not enough arguments, or cannot assign
  - Returning an error or a struct from a Go function to JavaScript
  - A script needs a console, and console.log is not defined
---

# Call Go functions from JavaScript

A VM has no files, no network and no `console`: scripts reach only what you hand them. The way to hand them a Go function is `VM.SetGlobal(name, v)`. It puts a property on the global object, and from then on every script in that VM can call it by name.

## An ordinary Go function

Give `SetGlobal` any Go function. beastjs converts each argument to the type of the matching parameter, and converts the results back:

```go
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"

	"github.com/liustack/beastjs"
)

type Point struct{ X, Y int }

func main() {
	vm, err := beastjs.NewVM(nil)
	if err != nil {
		log.Fatal(err)
	}
	defer vm.Close()

	must := func(err error) {
		if err != nil {
			log.Fatal(err)
		}
	}
	must(vm.SetGlobal("upper", strings.ToUpper))
	must(vm.SetGlobal("div", func(a, b int) (int, error) {
		if b == 0 {
			return 0, errors.New("division by zero")
		}
		return a / b, nil
	}))
	must(vm.SetGlobal("pair", func() (string, int) { return "a", 1 }))
	must(vm.SetGlobal("origin", func() Point { return Point{1, 2} }))
	must(vm.SetGlobal("norm", func(p Point) int { return p.X*p.X + p.Y*p.Y }))
	must(vm.SetGlobal("show", func(a ...int) { fmt.Println("show:", a) }))
	must(vm.SetGlobal("appName", "demo"))

	for _, js := range []string{
		`upper('go')`,
		`div(7, 2)`,
		`try { div(1, 0) } catch (e) { e.name + ': ' + e.message }`,
		`pair()`,
		`origin()`,
		`norm({X: 3, Y: 4})`,
		`show(1, 2, 3)`,
		`appName`,
		`try { div(1.5, 2) } catch (e) { e.message }`,
		`try { div(1) } catch (e) { e.message }`,
		`try { upper(1) } catch (e) { e.message }`,
	} {
		v, err := vm.Eval(context.Background(), js)
		fmt.Printf("%-58s => %v %v\n", js, v, err)
	}
}
```
```text
upper('go')                                                => GO <nil>
div(7, 2)                                                  => 3 <nil>
try { div(1, 0) } catch (e) { e.name + ': ' + e.message }  => TypeError: division by zero <nil>
pair()                                                     => ["a",1] <nil>
origin()                                                   => {"X":1,"Y":2} <nil>
norm({X: 3, Y: 4})                                         => 25 <nil>
show: [1 2 3]
show(1, 2, 3)                                              => undefined <nil>
appName                                                    => demo <nil>
try { div(1.5, 2) } catch (e) { e.message }                => calling div: cannot convert argument 1, 1.5, to int <nil>
try { div(1) } catch (e) { e.message }                     => not enough arguments in call to div <nil>
try { upper(1) } catch (e) { e.message }                   => calling upper: cannot assign float64 to string <nil>
```

The rules:

- **Results.** No result is `undefined`. One result is that value. Several results are an array. A last result of type `error` is thrown when it is not nil, and the other results are dropped. A struct comes out as an object, as `encoding/json` writes it (see [Pass values between Go and JavaScript](passing-values.md)).
- **Arguments.** A number goes to an integer parameter only when it is a whole number in the range of the type, so `div(1.5, 2)` is a `TypeError`. A parameter of type `any` gets a `float64`. An object or an array goes to a parameter that is a struct, a map, a slice or an array, or a pointer to one, as `encoding/json` reads it, so `norm` takes `{X: 3, Y: 4}` as a `Point`, and a value that does not fit is a `TypeError`. A parameter of type `*beastjs.Object` or `any` receives the object as an `*Object`, which you read with `Into`. A variadic parameter takes the rest of the arguments.
- **Wrong calls throw.** Too few or too many arguments, or an argument that does not fit, throw a `TypeError` that names the Go function. The script can catch it.
- **A returned error is a `TypeError`** in the script, with the text of the error.
- **Not a function?** `SetGlobal("appName", "demo")` puts any other Go value on the global object, converted as the arguments of `Call` are.

`SetGlobal` replaces a property of the same name, a built-in such as `Array` included. A name that cannot be redefined, such as `undefined` or a top-level `var` of a script, is an error.

## A fast function: `func(Args) (Value, error)`

An ordinary Go function converts its arguments and results with reflection. For a function that a script calls thousands of times, such as one per row of a table, write the function to read its arguments straight from `Args` and to return a `Value`. Nothing is converted and no reflection runs:

```go
package main

import (
	"context"
	"fmt"
	"log"

	"github.com/liustack/beastjs"
)

// A Builtin is made once for the whole process, so give it no state of its own.
var add = beastjs.NewBuiltin("add", 2, func(a beastjs.Args) (beastjs.Value, error) {
	x, ok1 := a.Number(0)
	y, ok2 := a.Number(1)
	if !ok1 || !ok2 {
		return beastjs.Value{}, &beastjs.Error{Name: "TypeError", Message: "add needs two numbers"}
	}
	return a.VM().NewFloat64(x + y), nil
})

func main() {
	vm, err := beastjs.NewVM(nil)
	if err != nil {
		log.Fatal(err)
	}
	defer vm.Close()

	if err := vm.SetGlobal("add", add); err != nil {
		log.Fatal(err)
	}

	// A function made for one VM may close over that VM's own state.
	calls := 0
	err = vm.SetGlobal("count", func(a beastjs.Args) (beastjs.Value, error) {
		calls++
		return a.VM().NewInt(calls), nil
	})
	if err != nil {
		log.Fatal(err)
	}

	for _, js := range []string{
		`add(2, 3)`,
		`try { add('x', 1) } catch (e) { e.name + ': ' + e.message }`,
		`count() + count() + count()`,
		`add.name + ' ' + add.length`,
	} {
		v, err := vm.Eval(context.Background(), js)
		fmt.Printf("%-62s => %v %v\n", js, v, err)
	}
}
```
```text
add(2, 3)                                                      => 5 <nil>
try { add('x', 1) } catch (e) { e.name + ': ' + e.message }    => TypeError: add needs two numbers <nil>
count() + count() + count()                                    => 6 <nil>
add.name + ' ' + add.length                                    => add 2 <nil>
```

- `Args` has `Len`, `Number`, `String`, `Bool`, `Value`, `This` and `VM`. `Number`, `String` and `Bool` give a value only for that type, and report `ok` false for any other. They convert nothing.
- `Args.StringLen(i)` reads the length of a string without copying it, so a function can refuse a string that is too long first. `Latin1` and `UTF16` give the engine's own characters of a string with no copy, for a function that scans many short strings.
- The `Value` you return goes to JavaScript. Return `beastjs.Value{}` for `undefined`. A `Value` that you did not make, such as an argument, must be returned as its `Dup`.
- An `*beastjs.Error` you return is thrown as the kind its `Name` says: `Error`, `TypeError`, `RangeError`, `SyntaxError`, `ReferenceError` or `InternalError`. Any other error is thrown as a `TypeError`.
- `Args.This()` is `this`: undefined when the function is called on its own, the object when it is called as a method.

You can pass such a function to `SetGlobal` directly, as `count` does above, and close over the state of that one VM. Or make a `*beastjs.Builtin` once with `NewBuiltin(name, length, fn)`, keep it in a package variable, and give it to every VM. A `Builtin` is shared by all VMs on all goroutines, so it must be safe for concurrent use, and a process has room for at most 32768 of them. A `Builtin` looks like a built-in such as `Math.max` to the script: it has a name and a length, no `prototype`, and cannot be called with `new`.

On an Apple M4, a call that adds two numbers takes about 30 ns as a `Builtin` and about 165 ns as an ordinary `func(x, y int) int`.

## When the Go function panics

A panic in a Go function does not become a JavaScript exception. It travels up through the script, with no `catch` or `finally` running on the way, and comes out of the `Eval` or `Call` that started the script. You can `recover` it there, and the VM works afterwards.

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

	if err := vm.SetGlobal("boom", func() { panic("kaboom") }); err != nil {
		log.Fatal(err)
	}

	func() {
		defer func() { fmt.Println("recovered in Go:", recover()) }()
		// The script's catch and finally do not run: the panic goes straight
		// through the script to the Go code that called Eval.
		vm.Eval(context.Background(), `try { boom() } catch (e) { globalThis.sawIt = true }`)
	}()

	v, err := vm.Eval(context.Background(), `typeof sawIt + ', and the VM still works: ' + (1 + 1)`)
	fmt.Println(v, err)
}
```
```text
recovered in Go: kaboom
undefined, and the VM still works: 2 <nil>
```

## When the Go function blocks

A Go function that waits, for a database or an HTTP request, holds the script and the goroutine until it returns, and the timeout does not cut it short: the script stops at its next step after the function returns. For work that waits, give `SetGlobal` a function made with `beastjs.Async`, which returns a promise to the script (see [Promises and async/await](promises-and-async.md)).

## Give scripts a console

A new VM has no `console`, and a library that calls `console.warn` fails with a `ReferenceError`. Add one made of Go functions. `Value.Set` puts a function on an object, as a property assignment does:

```go
package main

import (
	"context"
	"fmt"
	"log"
	"strings"

	"github.com/liustack/beastjs"
)

// installConsole gives the VM a console whose methods print to stdout.
func installConsole(vm *beastjs.VM) error {
	global := vm.GlobalObject()
	defer global.Free()
	console, err := vm.NewObject()
	if err != nil {
		return err
	}
	defer console.Free()

	for _, level := range []string{"log", "info", "warn", "error"} {
		err := console.Set(level, func(a beastjs.Args) (beastjs.Value, error) {
			parts := make([]string, a.Len())
			for i := range parts {
				if s, ok := a.String(i); ok {
					parts[i] = s
					continue
				}
				v := a.Value(i) // borrowed: no Free
				j, err := v.MarshalJSON()
				if err != nil {
					return beastjs.Value{}, err
				}
				parts[i] = string(j)
			}
			fmt.Printf("[js %s] %s\n", level, strings.Join(parts, " "))
			return beastjs.Value{}, nil
		})
		if err != nil {
			return err
		}
	}
	return global.Set("console", console)
}

func main() {
	vm, err := beastjs.NewVM(nil)
	if err != nil {
		log.Fatal(err)
	}
	defer vm.Close()
	if err := installConsole(vm); err != nil {
		log.Fatal(err)
	}
	_, err = vm.Eval(context.Background(), `console.log('hello', {a: 1}, [1, 2]); console.warn('careful')`)
	fmt.Println(err)
}
```
```text
[js log] hello {"a":1} [1,2]
[js warn] careful
<nil>
```

The function above reads strings as they are and writes everything else as JSON. Send the lines to your own logger instead of `fmt` if you have one.
