---
summary: 'How to run JavaScript from a Go program with beastjs: install it, make a VM, run code with Eval and Call, read the result as a Go value and close the VM'
description: 'Install beastjs and run JavaScript from Go: make a VM, evaluate code, call a function, read the result and handle an error. Pure Go, no cgo, no Node.'
audience: app
order: 1
read_when:
  - Starting with beastjs and wanting to run JavaScript from a Go program
  - Asked what a VM is, what Eval and Call return, or whether a VM can be used from several goroutines
  - Looking for a Go library that runs JavaScript with no cgo and no Node process
---

# Run JavaScript in Go

beastjs is a JavaScript engine for Go programs. You give it JavaScript as a string, and it runs it inside your Go process and hands the result back as a Go value. It is pure Go: no cgo, no C compiler, no Node process and no shared library, so `go build` and cross-compiling work as for any Go code. It runs modern JavaScript (ES2023, modules, async functions, `Proxy`, `BigInt`) and has `Intl`, `Temporal` and `URL` built in.

## Install

```sh
go get github.com/liustack/beastjs
```

It needs Go 1.26.6 or a later Go 1.27 patch release, and builds for linux, darwin and windows, on amd64 and arm64 (see [Go versions](go-versions.md)). To try a script before you write any Go, use the [`beastjs` command](command.md).

## A first program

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

	// Eval runs a script and returns the value of its last expression.
	sum, err := vm.Eval(ctx, `1 + 2`)
	fmt.Printf("%T %v %v\n", sum, sum, err)

	// What a script defines stays in the VM for the next call.
	if _, err := vm.Eval(ctx, `function greet(name) { return 'Hello, ' + name + '!' }`); err != nil {
		log.Fatal(err)
	}
	msg, err := vm.Call(ctx, "greet", "Go")
	fmt.Println(msg, err)

	// An exception is the error of the call.
	_, err = vm.Eval(ctx, `null.x`)
	fmt.Println(err)
}
```
```text
float64 3 <nil>
Hello, Go! <nil>
TypeError: cannot read property 'x' of null
```

`NewVM(nil)` makes a VM with the default settings. `Eval` runs a script and returns the value of its last expression. `Call` calls a function that a script defined, or a built-in such as `Math.max`, with Go values as the arguments. A thrown exception is the `error`, here `TypeError: cannot read property 'x' of null`.

## What a VM is

A VM is one JavaScript world: its own global object, its own memory and its own copy of every built-in. Whatever a script defines at the top level, `var`, `let`, `function` and `class`, stays in the VM, and the next `Eval` or `Call` sees it. Two VMs share nothing.

- **One goroutine at a time.** A VM runs one call at a time. If a second goroutine calls into a VM that is busy, the call panics with a message that says so. To run JavaScript on many goroutines, give each its own VM or keep a pool of them, as [Many VMs at once](../guides/many-vms-and-pools.md) shows.
- **Close it.** `Close` frees all the memory the VM holds. Calling it twice is fine, so `defer vm.Close()` after an explicit `Close` does no harm. After `Close`, every method that returns an error returns one that matches `beastjs.ErrClosed`.
- **It has limits.** A new VM stops a call after 10 seconds and takes at most 128 MiB, and a script that does more ends with an error, whatever it catches. See [Timeouts and memory limits](../guides/timeouts-and-memory-limits.md) to change them.

## Read the result

`Eval` and `Call` return `any`. A JavaScript number is always a `float64`, so `1 + 2` is `float64(3)`.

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

	for _, js := range []string{`42`, `'text'`, `true`, `null`, `undefined`, `({name: 'beastjs', tags: ['go', 'js']})`} {
		v, err := vm.Eval(context.Background(), js)
		fmt.Printf("%-42s %-18T %v %v\n", js, v, v, err)
	}

	v, _ := vm.Eval(context.Background(), `({name: 'beastjs', tags: ['go', 'js']})`)
	var lib struct {
		Name string   `json:"name"`
		Tags []string `json:"tags"`
	}
	if err := v.(*beastjs.Object).Into(&lib); err != nil {
		log.Fatal(err)
	}
	fmt.Printf("%+v\n", lib)
}
```
```text
42                                         float64            42 <nil>
'text'                                     string             text <nil>
true                                       bool               true <nil>
null                                       <nil>              <nil> <nil>
undefined                                  beastjs.Undefined  undefined <nil>
({name: 'beastjs', tags: ['go', 'js']})    *beastjs.Object    {"name":"beastjs","tags":["go","js"]} <nil>
{Name:beastjs Tags:[go js]}
```

An object or an array comes back as a `*beastjs.Object`, which holds its JSON. Read it with `Into`, as `json.Unmarshal` does, or print it. [Pass values between Go and JavaScript](../guides/passing-values.md) covers every type, in both directions, and the `Value` type for when you need to keep a JavaScript object and use it again.

## Where to go next

- Give JavaScript a Go function to call: [Call Go functions from JavaScript](../guides/calling-go-from-javascript.md).
- Stop a script that loops or eats memory: [Timeouts and memory limits](../guides/timeouts-and-memory-limits.md).
- Read what went wrong in a script: [Errors and stack traces](../guides/errors-and-stack-traces.md).
- Run code from npm: [Run npm packages in Go](../guides/npm-packages-and-modules.md).
- Render React to HTML: [Render React to HTML in Go](../guides/render-react.md).
- Look up a function: [the API reference](../reference/api.md).
