---
summary: 'How to render a React component to an HTML string inside a Go program with beastjs: bundle react-dom/server, the globals it needs, calling the render from Go, what package beastjs/tifa adds, and where a full framework (Tifa) fits'
description: 'Render React to HTML in Go with beastjs, no Node process: bundle react-dom/server, call renderToString from Go, and use the tifa package or the Tifa framework.'
audience: app
order: 9
read_when:
  - Server-side rendering React from a Go program, with no Node server beside it
  - react-dom/server fails to load with a ReferenceError for TextEncoder or MessageChannel
  - Asking what package beastjs/tifa and the __tifa_ functions are for
  - Choosing between rendering React yourself with beastjs and using the Tifa framework
---

# Render React to HTML in Go

A Go server can render React pages to HTML itself, inside its own process, with no Node server next to it. beastjs was built for this: it is the engine under [Tifa](https://tifago.com), a Go framework that renders React pages. This guide shows the plain way, with React and beastjs alone, and then says what the `beastjs/tifa` package is and when to reach for the framework.

## Render a component

You bundle your React code, with `react-dom/server`, into one file as for a browser (see [Run npm packages in Go](npm-packages-and-modules.md)). Go runs the file once per VM and calls a render function for each page.

**1. The React side.** `react-dom/server` looks for a `TextEncoder`, a `TextDecoder` and a `MessageChannel` when it loads, and a VM has none of them. `renderToString` does not stream, so the `MessageChannel` can be an empty stand-in, but the `TextEncoder` does real work and needs a real polyfill:

```js
// polyfills.js
import { TextEncoder, TextDecoder } from "@kayahr/text-encoding/no-encodings";

globalThis.TextEncoder = TextEncoder;
globalThis.TextDecoder = TextDecoder;
// Only streaming uses a MessageChannel, and renderToString does not stream.
globalThis.MessageChannel = class MessageChannel {
  constructor() {
    this.port1 = {};
    this.port2 = {};
  }
};
```

```jsx
// page.jsx
import "./polyfills.js"; // first: the imports run in this order
import { createElement as h } from "react";
import { renderToString } from "react-dom/server";

function Greeting({ name, items }) {
  return h(
    "main",
    { className: "page" },
    h("h1", null, "Hello, ", name, "!"),
    h("ul", null, items.map((item) => h("li", { key: item }, item))),
  );
}

globalThis.render = (props) => renderToString(h(Greeting, props));
```

```sh
pnpm add react react-dom @kayahr/text-encoding esbuild
pnpm exec esbuild page.jsx --bundle --format=iife --platform=browser --minify \
  --define:process.env.NODE_ENV='"production"' --outfile=page.js
```

`NODE_ENV` set to `"production"` gives you React's smaller, faster production build.

**2. The Go side.** Embed the bundle, run it, and call `render` with the page's data:

```go
package main

import (
	"context"
	_ "embed"
	"fmt"
	"log"

	"github.com/liustack/beastjs"
	"github.com/liustack/beastjs/tifa"
)

//go:embed page.js
var bundle string

func main() {
	vm, err := beastjs.NewVM(nil)
	if err != nil {
		log.Fatal(err)
	}
	defer vm.Close()

	// Defines the __tifa_* functions that a bundle built for tifa calls.
	// A plain bundle like this one does not use them, so this line is optional.
	if err := tifa.Register(vm); err != nil {
		log.Fatal(err)
	}

	ctx := context.Background()
	v, err := vm.EvalFileValue(ctx, "page.js", bundle)
	if err != nil {
		log.Fatal(err)
	}
	v.Free()

	// Data goes in as arguments, and the HTML comes out as a string.
	props := map[string]any{"name": "Ada", "items": []string{"Go", "<JS>"}}
	html, err := vm.Call(ctx, "render", props)
	fmt.Println(html)
	fmt.Println(err)

	fmt.Println(tifa.Hooks())
}
```
```text
<main class="page"><h1>Hello, <!-- -->Ada<!-- -->!</h1><ul><li>Go</li><li>&lt;JS&gt;</li></ul></main>
<nil>
[__tifa_random_bytes__ __tifa_murmur2__ __tifa_escape __tifa_copy_props __tifa_start_tag __tifa_end_tag __tifa_async_context__]
```

The data goes in as arguments, converted as in [Pass values between Go and JavaScript](passing-values.md), and the HTML comes out as a string. A render does no network or file work of its own: load what the page needs in Go first and pass it in. Text is escaped by React: `<JS>` came out as `&lt;JS&gt;`.

Use a [pool of VMs](many-vms-and-pools.md) to render many pages at once, and give each render a context with a deadline (see [Timeouts and memory limits](timeouts-and-memory-limits.md)). After any failed render, close the VM and use a new one.

## What `beastjs/tifa` adds

`github.com/liustack/beastjs/tifa` defines a few global functions on a VM, all named `__tifa_*`. Each is written in C inside the engine, and each does the work of one function that React or the emotion styling library calls over and over for every page:

| Function | Does the work of |
| --- | --- |
| `__tifa_escape(text)` | React DOM's `escapeTextForBrowser`: escapes text for HTML |
| `__tifa_start_tag(...)`, `__tifa_end_tag(tag)` | React DOM's functions that write the start tag of an element, with its attributes and style, and its end tag |
| `__tifa_copy_props(...)` | The loop in `createElement` and `cloneElement` that copies props |
| `__tifa_murmur2__(s)` | The string hash of `@emotion/hash` |
| `__tifa_random_bytes__(n)` | `n` random bytes from Go, as base64, which a bundle's `crypto.getRandomValues` reads |
| `__tifa_async_context__` | An object that carries an async context through promises, for `AsyncLocalStorage` |

`tifa.Register(vm)` defines all of them, before the bundle runs, once on a new VM. `tifa.RegisterHook(vm, name)` defines one, and `tifa.Hooks()` lists the names.

Defining them changes nothing by itself. A bundle uses them only if its code asks for them, and a bundle made as above never does: it runs the same on a VM with or without them. The bundles of the Tifa framework do ask, because Tifa's build rewrites parts of React DOM in them to call these functions.

This package serves Tifa. Its names and what they do follow the bundles Tifa builds and change with them, with no promise to other programs. Treat it as an optional speed-up for a bundle that was built to use it, and do not depend on it for anything else.

## When to use Tifa instead

Rendering a component is the small part of serving a page. The rest is routes, loading data before the render, caching, background jobs, a dev server and a build. [Tifa](https://tifago.com) is a Go framework that does all of it on top of beastjs: Go loads the data and handles requests, React renders the page to complete HTML in a pool of VMs, and the browser takes over with TanStack Router. It runs as one process, with no Node at runtime. Use beastjs alone when you only need to turn a component into HTML inside a Go program you already have.
