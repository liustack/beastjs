---
summary: 'What beastjs is, who it is for, a first program that runs JavaScript from Go, how these docs are organized and where to start'
description: 'beastjs is a pure Go JavaScript engine for running JavaScript in Go with no cgo and no Node. See what it does, a first program, and where to read next.'
audience: app
order: 1
read_when:
  - Looking for a JavaScript engine for Go that needs no cgo and no Node process
  - Meeting beastjs for the first time and wondering what it is and whether it fits
  - Not sure which doc to read first, or where to find a topic
---

# beastjs docs

beastjs is the fastest pure Go JavaScript engine for rendering React. Your Go server renders React pages itself, faster than C QuickJS on the same code, in one static binary with no cgo and no Node process beside it.

It is for Go programs that need to run JavaScript, such as rendering React on the server. The engine runs ES2023 with modules, async generators, proxies, BigInt, and `Intl` in every Chromium locale and `Temporal`, both built in. It is built for [tifa](https://github.com/liustack/tifa), a Go framework for React pages.

It is an engine, not Node: there is no `require`, `fs` or `process`. Code from npm runs unchanged once it is bundled as for a browser, as React is.

## A first look

```sh
go get github.com/liustack/beastjs
```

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

`NewVM` makes a VM, `Eval` runs a script and returns the value of its last expression, and `Call` calls a function the script defined. An exception thrown by the script comes back as the `error`. A VM runs one call at a time, so give each goroutine its own VM or keep a pool.

## How the docs are organized

- [Start](run-javascript-in-go.md): run your first JavaScript from Go, pick the Go version to build with, run a script with the `beastjs` command without writing Go, and move a program over from modernc.org/quickjs.
- [Guides](../guides/passing-values.md): pass values between Go and JavaScript, call Go from scripts, stop runaway code, read errors, use promises, run npm packages, share work between goroutines, run untrusted code and render React.
- [Reference](../reference/api.md): look up the Go API by task, what a VM has built in and what it leaves out, where sloppy code differs from Node, and how the engine compares with others.

## What you should know first

- **Go.** beastjs is a Go module, and you call it from Go code. It supports Go 1.26.6 through all Go 1.27 patch releases, on linux, darwin and windows, on amd64 and arm64.
- **No cgo, no C compiler.** It builds with `CGO_ENABLED=0` and cross-compiles like ordinary Go code. [Go versions](go-versions.md) says what happens when a new Go minor release comes out.
- **JavaScript, bundled for a browser.** beastjs is an engine, not Node. Code from npm runs unchanged once it is bundled as for a browser, as React is.

## Next steps

- [Run JavaScript in Go](run-javascript-in-go.md): install it, make a VM, run code with `Eval` and `Call`, and read the result.
- [Pass values between Go and JavaScript](../guides/passing-values.md): structs, maps, numbers and strings across the line.
- [Render React to HTML in Go](../guides/render-react.md): render React pages on a Go server.
- [beastjs Go API reference](../reference/api.md): find the Go function that does a job.
