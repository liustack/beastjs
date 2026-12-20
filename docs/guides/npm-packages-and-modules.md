---
summary: 'How to run npm packages in beastjs: bundle them with esbuild, Vite or Rollup into one file as for a browser, evaluate it, call into it, split code with EvalModule, and which globals npm code expects that a VM does not have'
description: 'Run npm packages in Go: bundle them with esbuild into one file, load it into a beastjs VM, call its functions, and fix ReferenceErrors for missing globals.'
audience: app
order: 6
read_when:
  - Running an npm package, such as a Markdown renderer or a validation library, from Go
  - require is not defined, process is not defined, or import is a syntax error
  - A bundle fails to load with a ReferenceError for TextEncoder, console, setTimeout or MessageChannel
  - Asking how ES modules and import work in beastjs
---

# Run npm packages in Go

Most npm packages run in beastjs as they are, once they are bundled the way a browser needs them. The engine is not Node: it has no `require`, no `process`, no `fs` and no module loader that reads files. So you do the module work before Go sees the code: **bundle the package and its dependencies into one file, and evaluate that file.**

## Bundle, then evaluate

Take [marked](https://github.com/markedjs/marked), a Markdown library. Write a small entry file that puts what you want on the global object:

```js
// entry.js
import { marked } from "marked";

globalThis.renderMarkdown = (text) => marked.parse(text);
```

Bundle it with esbuild (Vite and Rollup work the same way). Choose the browser platform and an IIFE, which is a function that runs at once and leaves nothing but what you put on `globalThis`:

```sh
pnpm add marked esbuild
pnpm exec esbuild entry.js --bundle --format=iife --platform=browser --minify --outfile=md.js
```

Then embed the file in your Go program and run it once per VM:

```go
package main

import (
	"context"
	_ "embed"
	"fmt"
	"log"

	"github.com/liustack/beastjs"
)

//go:embed md.js
var bundle string

func main() {
	vm, err := beastjs.NewVM(nil)
	if err != nil {
		log.Fatal(err)
	}
	defer vm.Close()
	ctx := context.Background()

	// Run the bundle once. It defines renderMarkdown on the global object.
	v, err := vm.EvalFileValue(ctx, "md.js", bundle)
	if err != nil {
		log.Fatal(err)
	}
	v.Free()

	html, err := vm.Call(ctx, "renderMarkdown", "# Hello\n\nSome *Go* and **JavaScript**.")
	fmt.Print(html)
	fmt.Println(err)
}
```
```text
<h1>Hello</h1>
<p>Some <em>Go</em> and <strong>JavaScript</strong>.</p>
<nil>
```

`EvalFileValue` runs the script under a name, so errors and stack traces say `md.js`, and returns a `Value` that you free. Afterwards `renderMarkdown` is a global of the VM, and `Call` reaches it.

A bundle runs once per VM, which takes time. To run it on many VMs, compile it once: see [Many VMs at once](many-vms-and-pools.md#compile-once-share-the-bytecode).

## Modules and `import`

A bundle needs no loader, because the bundler already joined the files. If you want ES modules in the VM itself, `EvalModule(ctx, name, js)` runs one module under a name, and a module run later can `import` it by that name. The engine never reads a file to find one, so run each dependency first:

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

	// There is no module loader: run each dependency first, by the name
	// the importing module uses.
	if err := vm.EvalModule(ctx, "lib/math.mjs", `export const double = (n) => n * 2`); err != nil {
		log.Fatal(err)
	}
	err = vm.EvalModule(ctx, "main.mjs", `
import { double } from "lib/math.mjs"
globalThis.answer = double(21)
`)
	answer, _ := vm.Eval(ctx, `answer`)
	fmt.Println(answer, err)

	// A module that was never run cannot be imported.
	err = vm.EvalModule(ctx, "other.mjs", `import { x } from "./missing.mjs"`)
	fmt.Println(err)

	// Scripts have no import, require or process.
	for _, js := range []string{`import { double } from "lib/math.mjs"`, `require('fs')`, `process.env.NODE_ENV`} {
		_, err := vm.Eval(ctx, js)
		fmt.Println(err)
	}
}
```
```text
42 <nil>
ReferenceError: could not load module 'missing.mjs'
SyntaxError: expecting '('
ReferenceError: 'require' is not defined
ReferenceError: 'process' is not defined
```

- A relative path is resolved against the name of the module that imports it: `lib/main.mjs` importing `./util.mjs` gets the module named `lib/util.mjs`. A module that was never run is an error, `could not load module 'missing.mjs'` above.
- `EvalModule` returns only an error. A module hands a result to Go by setting a global, or by calling a Go function you gave it.
- `import` and `export` in a script, which `Eval` runs, are a syntax error. `import()` works inside a module.
- Code in a module is strict. See [Strict mode and sloppy mode](../reference/strict-and-sloppy.md) for the few places where a script that is not a module differs from Node.

## When the bundle fails to load

Bundles written for the browser or for Node assume globals a bare VM does not have. The error names the first one, as `ReferenceError: 'TextEncoder' is not defined`. These are what is missing:

| Global | What to do |
| --- | --- |
| `process`, such as `process.env.NODE_ENV` | Replace it at build time: `--define:process.env.NODE_ENV='"production"'` |
| `global` | Build with `--define:global=globalThis` |
| `require`, `module`, `exports` | Bundle for the browser: the bundler removes them |
| `console` | Add one with Go functions: see [Call Go functions from JavaScript](calling-go-from-javascript.md#give-scripts-a-console) |
| `setTimeout`, `setInterval`, `queueMicrotask` | See [Promises and async/await](promises-and-async.md#when-a-script-wants-settimeout) |
| `TextEncoder`, `TextDecoder` | Import a polyfill from npm, before the package that needs it |
| `atob`, `btoa`, `structuredClone`, `crypto`, `performance`, `AbortController`, `Event`, `MessageChannel`, `DOMException` | Give a stand-in that only does what the package uses, or a polyfill from npm |
| `fetch`, `Request`, `Response`, `Headers` | Give a Go function made with `beastjs.Async` (see [Promises and async/await](promises-and-async.md#go-functions-that-wait)) |
| `window`, `document`, `navigator`, `localStorage` | Not for a server. Use a package build for the server, or set what the package reads |
| `Buffer`, `WebAssembly` | Not available |

[What is built in and what is left out](../reference/built-in.md) has the full list of what a VM has: `Intl`, `Temporal`, `URL` and `URLSearchParams` are in, and so is the rest of ES2023.

Polyfills must run before the package that needs them, so import them first. In an ES module bundle, imports run in the order they are written:

```js
// polyfills.js
import { TextEncoder, TextDecoder } from "@kayahr/text-encoding/no-encodings";

globalThis.TextEncoder = TextEncoder;
globalThis.TextDecoder = TextDecoder;
```

```js
// entry.js
import "./polyfills.js";
import { renderToString } from "react-dom/server";
```

[Render React to HTML in Go](render-react.md) uses this to load React's server renderer.

## Check what you ship

Run the bundle in the VM before you ship it. A missing global shows up the first time code reaches it, which can be well after load, so run the code paths your program uses with real input.
