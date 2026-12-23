---
summary: 'What a beastjs VM has built in (the language, Intl, Temporal, URL, TextEncoder and TextDecoder, a clock, the fmt package) and what it leaves out (console, timers, fetch, fs, require, process, Buffer, atob and more), with what to do about each'
description: 'See what JavaScript a beastjs VM has, Intl, Temporal, URL and TextEncoder, and which APIs are missing: console, setTimeout, fetch, require, process and more.'
audience: app
order: 2
read_when:
  - A script fails with is not defined, such as console, setTimeout, fetch, atob, require or process
  - Asking which JavaScript features, locales and time zones a beastjs VM supports
  - Asking whether a beastjs VM has URL, TextEncoder or TextDecoder, and which encodings they know
  - Making a binary smaller by leaving Intl and Temporal out
  - Asking how Date, Intl and Temporal get the time and the time zone
---

# What is built in and what is left out

A beastjs VM is a JavaScript engine and nothing more. It has the language, the standard library of the language and a few web standards that need no host. It has nothing that talks to the outside: no `console`, no timers, no network, no files. This page lists both sides.

## What is built in

- **The language.** ES2023 with modules, `async` functions and generators, `Proxy`, `BigInt`, typed arrays, `WeakRef` and `FinalizationRegistry`. Some newer methods are there too, such as `Object.groupBy`, `Array.prototype.toSorted`, `Promise.withResolvers`, `Set.prototype.union` and `Float16Array`.
- **`Intl`**, in every locale Chromium has: `NumberFormat`, `DateTimeFormat`, `Collator`, `PluralRules`, `RelativeTimeFormat`, `ListFormat`, `Segmenter`, `DisplayNames` and the rest. The `toLocaleString` methods and `localeCompare` use it, with `en-US` when no locale is given.
- **`Temporal`**, every type and method V8 ships.
- **`URL` and `URLSearchParams`**, the whole standard, parsed in Go.
- **`TextEncoder` and `TextDecoder`**, with `encodeInto`, `stream`, `fatal` and `ignoreBOM`. They write and read UTF-8, and a `TextDecoder` also reads windows-1252, which is what `'ascii'`, `'latin1'` and `'iso-8859-1'` name in the Encoding standard. `new TextDecoder` with the name of any other encoding, such as `'utf-16le'`, throws a `RangeError`. The streams `TextEncoderStream` and `TextDecoderStream` are not there.

Each of the last four is made the first time a script touches it, so a VM that never does pays only for the names.

```go
package main

import (
	"context"
	"fmt"
	"log"

	"github.com/liustack/beastjs"
)

func main() {
	vm, err := beastjs.NewVM(&beastjs.Options{TimeZone: "Europe/Berlin"})
	if err != nil {
		log.Fatal(err)
	}
	defer vm.Close()

	for _, js := range []string{
		`new Intl.NumberFormat('de-DE', {style: 'currency', currency: 'EUR'}).format(1234.5)`,
		`new Intl.DateTimeFormat('en-US', {dateStyle: 'long'}).format(new Date(0))`,
		`new Date(0).toLocaleString('ja-JP')`,
		`['ä', 'a', 'z'].sort(new Intl.Collator('de').compare).join('')`,
		`Temporal.PlainDate.from('2026-12-20').add({days: 12}).toString()`,
		`Temporal.Now.timeZoneId()`,
		`new URL('../a?b=1#c', 'https://example.com/x/y/z').href`,
		`new URLSearchParams({q: 'go js', n: '2'}).toString()`,
		`new TextEncoder().encode('5 €').join()`,
		`new TextDecoder().decode(new Uint8Array([53, 32, 226, 130, 172]))`,
		`Object.groupBy([1, 2, 3], (n) => (n % 2 ? 'odd' : 'even')).odd.length`,
		`[3, 1, 2].toSorted().join()`,
	} {
		v, err := vm.Eval(context.Background(), js)
		fmt.Printf("%-84s %v %v\n", js, v, err)
	}
}
```
```text
new Intl.NumberFormat('de-DE', {style: 'currency', currency: 'EUR'}).format(1234.5)  1.234,50 € <nil>
new Intl.DateTimeFormat('en-US', {dateStyle: 'long'}).format(new Date(0))            January 1, 1970 <nil>
new Date(0).toLocaleString('ja-JP')                                                  1970/1/1 1:00:00 <nil>
['ä', 'a', 'z'].sort(new Intl.Collator('de').compare).join('')                       aäz <nil>
Temporal.PlainDate.from('2026-12-20').add({days: 12}).toString()                     2027-01-01 <nil>
Temporal.Now.timeZoneId()                                                            Europe/Berlin <nil>
new URL('../a?b=1#c', 'https://example.com/x/y/z').href                              https://example.com/x/a?b=1#c <nil>
new URLSearchParams({q: 'go js', n: '2'}).toString()                                 q=go+js&n=2 <nil>
new TextEncoder().encode('5 €').join()                                               53,32,226,130,172 <nil>
new TextDecoder().decode(new Uint8Array([53, 32, 226, 130, 172]))                    5 € <nil>
Object.groupBy([1, 2, 3], (n) => (n % 2 ? 'odd' : 'even')).odd.length                2 <nil>
[3, 1, 2].toSorted().join()                                                          1,2,3 <nil>
```

### Time zones and the clock

The time zone data is built into the binary, so the host's zoneinfo and the `TZ` variable are never read, and a page renders the same on every machine.

- **`Options.TimeZone`** is the default time zone of `Intl` and `Temporal.Now`, such as `"Europe/Berlin"`. It is `"UTC"` by default. The local time of `Date` is UTC whatever you set, so `new Date().getHours()` is the hour in UTC.
- **`Options.Clock`**, or `vm.SetClock(now)` between calls, is the wall clock of the VM: `Date.now()`, `new Date()`, `Intl`'s current time and `Temporal.Now` all read it. Set it to a fixed time in a test, or to the time a request started. `vm.Now()` reads it. A clock function must not block, and must be safe for concurrent calls if several VMs share it.

### Leave Intl and Temporal out

`Intl` and `Temporal` come with large locale and zone tables. A build with the tag `beastjs_nointl` leaves their code and data out of the binary:

```sh
go build -tags beastjs_nointl ./...
```

A program that only imports package `beastjs` came to 10.5 MiB with the tag and 22.8 MiB without it, built for linux/amd64 with Go 1.27.5. The VM still has `URL`, `URLSearchParams`, `TextEncoder` and `TextDecoder`. In such a build, `Options.TimeZone` is an error, and `toLocaleString`, `toLocaleDateString`, `toLocaleTimeString`, `localeCompare`, `toLocaleUpperCase` and `toLocaleLowerCase` throw a `TypeError` that names the tag when you give them a locale or options. Called with neither, they answer as usual.

### The fmt package

Package `github.com/liustack/beastjs/fmt` gives a VM some of Go's `fmt`: `fmt.printf`, `fmt.println`, `fmt.sprint` and `fmt.sprintf`. It is the module's own way to let a script print, and it formats with Go's verbs. It is not on a new VM until you register it. `Register` takes the object to put `fmt` on, normally the global object, and `Writer` chooses where `printf` and `println` write (standard output by default):

```go
package main

import (
	"bytes"
	"context"
	"fmt"
	"log"

	"github.com/liustack/beastjs"
	beastfmt "github.com/liustack/beastjs/fmt"
)

func main() {
	vm, err := beastjs.NewVM(nil)
	if err != nil {
		log.Fatal(err)
	}
	defer vm.Close()

	var out bytes.Buffer
	global := vm.GlobalObject()
	defer global.Free()
	if err := beastfmt.Register(global, beastfmt.Writer(&out)); err != nil {
		log.Fatal(err)
	}

	s, err := vm.Eval(context.Background(), `
fmt.println('written to the buffer', 42);
fmt.sprintf('%05.1f | %x | %q', 3.14159, 255, 'hi')
`)
	fmt.Println(s, err)
	fmt.Printf("buffer: %q\n", out.String())
}
```
```text
003.1 | ff | "hi" <nil>
buffer: "written to the buffer 42\n"
```

A whole number between the limits of `int32` reaches Go as an `int`, so `%d` and `%x` take `3`. A number that is not whole is a `float64`, so `%f` takes `3.5` but not `3`.

## What is left out

None of these exist in a new VM. A script or a library that uses one fails with a `ReferenceError` that names it, such as `'console' is not defined`.

| Missing | What to do |
| --- | --- |
| `console`, `print` | Add them with Go functions: [Give scripts a console](../guides/calling-go-from-javascript.md#give-scripts-a-console). The `beastjs` command has `print` and `console` |
| `setTimeout`, `setInterval`, `setImmediate`, `queueMicrotask` | [When a script wants setTimeout](../guides/promises-and-async.md#when-a-script-wants-settimeout) |
| `fetch`, `Request`, `Response`, `Headers`, `XMLHttpRequest`, `WebSocket` | A Go function made with `beastjs.Async`: [Go functions that wait](../guides/promises-and-async.md#go-functions-that-wait) |
| `require`, `module`, `exports`, `process`, `Buffer`, `global`, `fs` | Bundle the code for the browser: [Run npm packages in Go](../guides/npm-packages-and-modules.md) |
| `atob`, `btoa`, `structuredClone`, `crypto`, `performance`, `AbortController`, `Event`, `EventTarget`, `MessageChannel`, `DOMException`, streams | A polyfill from npm, or a stand-in: [When the bundle fails to load](../guides/npm-packages-and-modules.md#when-the-bundle-fails-to-load) |
| `window`, `document`, `navigator`, `location`, `localStorage` | Not available on a server |
| `WebAssembly` | Not available |
| `Array.fromAsync`, `Error.captureStackTrace` | Not available |
| `import.meta.url` | `import.meta` exists, but has no `url` |

A VM does not stop a script from using `eval` or `new Function`. Code that these make is sloppy mode unless it starts with `"use strict"`: see [Strict mode and sloppy mode](strict-and-sloppy.md).
