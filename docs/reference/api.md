---
summary: 'A lookup list of the beastjs Go API grouped by what each function is for, with the release each came in and the guide that explains it'
description: 'Find the beastjs Go function you need by task: making a VM, values, calling Go, stopping a call, errors, memory and GC, time and locales, and the tifa package.'
audience: app
order: 1
read_when:
  - Looking for the Go function or type that does a job, such as stopping a call, reading an error or collecting memory
  - Adding a function or type to the Go API (add it here, with its release)
  - Asking which release added a function
  - Asking what a VM is good for after a stop, or after running out of memory
---

# beastjs Go API reference

Every function and type is documented at [pkg.go.dev](https://pkg.go.dev/github.com/liustack/beastjs). This page is the map: what each one is for, the release it came in, and the guide that explains it. New to the module? Start with [Run JavaScript in Go](../start/run-javascript-in-go.md).

Releases up to v0.31.12 were published as `github.com/liustack/slowjs` (v0.30.0 to v0.30.7 as `github.com/liustack/quickjs`), and v0.32.0 as `github.com/liustack/tifajs`. v0.36.0 is the release that gave the API its present shape, so most entries name it.

## Making a VM

- **`NewVM(*Options)`** (v0.36.0): make a VM. Every setting is a field of `Options`: `MemoryLimit`, `Timeout`, `StackDepth`, `TimeZone`, `Clock`, `Strip` and `TrackRejections`. A nil `*Options` and a zero field are the defaults, and a setting that makes no sense is an error that says what to give. See [Timeouts and memory limits](../guides/timeouts-and-memory-limits.md).
- **`VM.Close()`**: free the VM and all it holds. Closing twice does nothing.
- **`DefaultMemoryLimit`, `DefaultTimeout`, `NoLimit`** (v0.33.8): 128 MiB, 10 seconds, and the value that takes a limit off.
- **`VM.SetTimeout(d)`** (v0.36.0): change the timeout for the next calls. **`VM.SetGCThreshold(n)`**: change the threshold of the next collection. **`VM.SetClock(now)`** (v0.28.2): change the clock.
- **`VM.OnClose(f)`** (v0.27.0): run `f` when the VM closes, so a package that keeps a table of VMs can drop its entry.

## Values, scripts and modules

Guides: [Run JavaScript in Go](../start/run-javascript-in-go.md), [Pass values between Go and JavaScript](../guides/passing-values.md), [Run npm packages in Go](../guides/npm-packages-and-modules.md).

- **`VM.Eval(ctx, js)`, `VM.EvalValue(ctx, js)`, `VM.EvalFileValue(ctx, name, js)`** (v0.36.0): run a script. `Eval` returns a Go value, `EvalValue` a `Value` to free, and `EvalFileValue` runs the script under a file name.
- **`VM.EvalModule(ctx, name, js)`** (v0.36.0): run an ES module to its end, top-level `await` included. A later module imports it by `name`.
- **`VM.Call(ctx, function, args...)`, `VM.CallValue`**: call a function given by its source, such as `"parseInt"` or `"obj.method"`.
- **`VM.Compile(ctx, name, js)`, `VM.CompileModule`, `VM.EvalBytecode(ctx, b)`** (v0.36.0): compile once, run in many VMs. See [Many VMs at once](../guides/many-vms-and-pools.md).
- **`VM.RunUntilIdle(ctx)`** (v0.36.0): run the queued promise jobs and wait for async Go functions. **`VM.Await(ctx, v)`**: wait for one promise. See [Promises and async/await](../guides/promises-and-async.md).
- **`Value`** (ownership rule: v0.36.0): a reference to a JavaScript value. `Free`, `Dup`, `Get`, `GetValue`, `Set`, `Call`, `CallValue`, `Any`, `MarshalJSON`, `IsUndefined` and `VM`. Only a value a method returns is yours to free. `VM.NewObject`, `NewArray`, `NewString`, `NewStringLatin1`, `NewStringUTF16`, `NewInt`, `NewFloat64` and `GlobalObject` make values.
- **`Object`, `Undefined`, `Unsupported`**: the Go forms of an object or array, of `undefined` and of a value with no Go form, such as a symbol. A number is always a `float64` (v0.36.0).

## Stopping a call

Guide: [Timeouts and memory limits](../guides/timeouts-and-memory-limits.md).

- **A `context.Context` first in every method that evaluates a script or calls a function** (v0.36.0). The call ends at the earlier of the deadline of `ctx` and the eval timeout, or when `ctx` is cancelled. Methods that run JavaScript but take no `ctx` (`Value.Get`, `Value.GetValue`, `Value.Set`, `Value.Any`, `Value.MarshalJSON`, `ErrorFromValue`, `UnhandledRejections`) stop only at the eval timeout. `Interrupt` is gone: cancel the `ctx`.
- **The eval timeout counts each outermost call** (v0.36.0). A call a Go function makes back into the VM shares the time left. The time `Await` waits for a Go function is not counted, and the deadline of a `ctx` counts all the time.

## Calling Go from JavaScript

Guides: [Call Go functions from JavaScript](../guides/calling-go-from-javascript.md), [Promises and async/await](../guides/promises-and-async.md).

- **`VM.SetGlobal(name, v)`** (v0.36.0): put a Go function or value on the global object. `v` is a `*Builtin`, a `func(Args) (Value, error)`, `Async(f)`, any other Go function (arguments and results convert by type), a `Value`, or any other Go value.
- **`NewBuiltin(name, length, fn)`** (v0.26.17) and **`Args`**: a Go function that converts nothing and costs about as much as a call of a JavaScript function. `Args` has `Len`, `Number`, `String`, `WTF8`, `StringLen` (v0.30.3), `Latin1`, `UTF16`, `Bool`, `Value`, `This` and `VM`.
- **`Async(f)`** (v0.36.0, as `RegisterAsyncFunc` v0.33.9): a Go function that waits, run on its own goroutine while the script gets a promise. **`ErrNeverSettles`** (v0.33.10): the error of an `Await` or a top-level `await` that nothing can settle.
- **`AsyncContextBuiltins()`** (v0.36.0): two functions that read and set the async context that promise jobs carry, for an `AsyncLocalStorage`.
- **Long strings and results** (v0.30.3): `Args.String`, `Args.WTF8`, the `NewString` functions and the conversion of results stop at the end of the call's `ctx`, the eval timeout or an uncatchable error.

## Errors

Guides: [Errors and stack traces](../guides/errors-and-stack-traces.md), [Timeouts and memory limits](../guides/timeouts-and-memory-limits.md#tell-what-ended-the-call).

- **`*Error`, `ErrorFromValue(v)`**: an exception read into Go, with `Name`, `Message`, `Stack` and, for a syntax error, `FileName`, `LineNumber` and `ColumnNumber`. The `Error()` of one made in Go is `Name: Message` (v0.26.17).
- **`errors.Is` with `ErrOutOfMemory`, `ErrInterrupted`, `ErrBroken` and `ErrClosed`** (v0.36.0): why a call ended, which no script can fake. `ErrInterrupted` is a stop: the eval timeout, which also matches `context.DeadlineExceeded`, or the end of the `ctx`, which also matches `ctx.Err()`. `ErrBroken` is a VM good only for `Close`. `ErrClosed` is a closed VM, and every method that returns an error returns it, where it panicked before. `MemorySize`, `MemoryFree` and `GCThreshold` return 0 after `Close`.
- **`Options.TrackRejections` and `VM.UnhandledRejections()`** (v0.31.1, an option: v0.36.0): keep the promises rejected with no handler, at most `TrackRejections` of them, and take them after a script and its jobs, each reason read as an `*Error` with its texts cut to 8 KiB. A VM keeps none unless asked.
- **A VM used by two goroutines at once** (v0.33.8): a call that starts while another goroutine runs one in the VM panics with a message that says so, before it changes anything, and the call that runs goes on. A Go function that JavaScript called may call the VM again on its goroutine, and a pool may pass a VM from one goroutine to another between calls. While JavaScript waits in a Go function, a call of another goroutine cannot be told from one of the function and is not always caught: what happens then is undefined.
- **`NewVM` on a windows/arm64 machine whose CPU state at a fault may not fit below a goroutine stack** (v0.31.12): returns an error that names the extended state windows turns on, and makes no VM. This is the case for SME, for SVE with vectors longer than 256 bits, and when windows does not say.

### What a VM is good for after a stop

A call that a stop or running out of memory ends leaves the VM in one of two states. tifa closes a VM after any failed render, so neither matters there. (v0.31.7, and what a stop clears: v0.36.0.)

- **After a stop (`ErrInterrupted`) or running out of memory (`ErrOutOfMemory`)**, when `errors.Is(err, ErrBroken)` is false, every method works: reading values, `MemoryUsage`, `GC`, more calls, and `Close`, which frees all the VM holds. The outermost call the stop ended leaves none of its async work to the next call: the jobs still queued are dropped, `FinalizationRegistry` callbacks included, also those an earlier call left for `RunUntilIdle`. The calls of `Async` functions in flight are dropped and their `ctx` cancelled. The async context of `AsyncContextBuiltins` goes back to the one the call started with, and the rejections `TrackRejections` kept during the call are forgotten. The promises that work would have settled stay pending for good, and an `Await` of one returns `ErrNeverSettles` once no job is left and no other call is in flight.
- **What JavaScript itself was left with stays**, as after `TerminateExecution` in V8. A `finally` the stop skipped never runs, so a counter or a variable it would have put back keeps its value. A cache written halfway stays so: a library that builds what it needs the first time it is used, as Highlight.js compiles a language, may fail on every later call. A promise kept in a variable (`cache ??= load()`) while it was pending stays pending for good. A module stopped while it was evaluated is recorded as failed, so every later `import` of it is rejected. A global `let` whose initializer was stopped stays uninitialized. A program that keeps a VM after a stop must expect such errors from its scripts: the surest is to close the VM at the first one.
- **After a kill** (`errors.Is(err, ErrBroken)`, with `ErrInterrupted` too for the call the kill ended), the VM is good only for `Close`. `MemorySize`, `MemoryFree` and `GCThreshold` still work, the methods that return an error, `GC`, `ReleaseMemory` and `SetGCThreshold` among them, return one that matches `ErrBroken`, and the others, `MemoryUsage` among them, panic.

A call that returns a value leaves no exception pending in the VM, even after a stop.

## Memory and GC

Guide: [Many VMs at once](../guides/many-vms-and-pools.md).

- **`VM.GC(ctx, kind)`** (v0.36.0): collect now, `FullGC` or `YoungGC` (v0.27.3), then run the `FinalizationRegistry` callbacks the collection queued, and the jobs they queue. `YoungGC` collects only what was made since the last collection, so it costs about the garbage of one render. `ExampleVM_GC` shows what tifa's pool does.
- **`VM.MemorySize()` and `VM.GCThreshold()`** (v0.26.17, in `int64`: v0.36.0): the memory a VM takes, and the threshold of its next collection. Every count of bytes in the API is an `int64`.
- **`VM.MemoryFree()`** (v0.31.4): the part of `MemorySize` that no block in use holds. After a full `GC`, `MemorySize() - MemoryFree()` is what the live objects take, which a pool can use to judge a VM that grows.
- **`VM.MemoryUsage()` and `VM.ReleaseMemory()`** (v0.26.17): see what a VM holds, and give the memory it keeps free back to the system.
- **`SharedBytecode`, `NewSharedBytecode(bytecode)`** (v0.28.1, one `EvalBytecode`: v0.36.0): bytecode that many VMs load from one copy, which keeps the source text and line tables once for the process. `Bytes`, `Len` and `Close`.
- **Kept shapes** (v0.26.16): a VM keeps up to 2048 shapes of plain objects, the engine's record of which keys an object has, for the next object with the same keys. Not a setting any more.

## Source and time

Guides: [Errors and stack traces](../guides/errors-and-stack-traces.md#name-your-scripts), [What is built in and what is left out](built-in.md).

- **`Options.Strip`**, `StripSource` and `StripDebug` (v0.26.17): compile functions without their source (`toString` shows `[native code]`) or without line and column numbers.
- **`VM.EvalFileValue`** (v0.31.0): the name of a script in its stack frames and syntax errors. A comment **`//# sourceURL=NAME`** (v0.33.9) names code compiled from a string.
- **`Options.Clock`, `VM.SetClock(now)` and `VM.Now()`** (v0.28.2): the wall clock of a VM, which `Date`, `Intl` and `Temporal` read. nil is `time.Now`.
- **`Options.TimeZone`** (v0.34.0, an option: v0.36.0): the default time zone of `Intl` and `Temporal.Now`, UTC by default. An unknown name is an error from `NewVM`.
- **`Temporal`** (v0.27.0), **`URL` and `URLSearchParams`** (v0.30.3) and **`Intl`**: built into every VM since v0.34.0, each made the first time a script uses it. The packages `intl`, `temporal` and `url` are gone (v0.35.0).
- **`TextEncoder` and `TextDecoder`** (v0.36.3): built into every VM, for UTF-8, and made the first time a script uses either. A `TextDecoder` also reads windows-1252 (v0.36.6).
- **The build tag `beastjs_nointl`** (v0.34.0): leaves `Intl` and `Temporal`, their code and their data, out of the binary. A `TimeZone` in `Options` is then an error, and `toLocaleString`, `toLocaleDateString`, `toLocaleTimeString`, `localeCompare`, `toLocaleUpperCase` and `toLocaleLowerCase` throw a `TypeError` that names the tag when they are given a locale or options (v0.33.8).

## Rendering React faster

Guide: [Render React to HTML in Go](../guides/render-react.md).

Package `github.com/liustack/beastjs/tifa` (v0.31.1) serves tifa only: its names and what they do follow the bundles tifa builds. `tifa.Register(vm)` defines the functions named `__tifa_*` on a VM, `tifa.RegisterHook(vm, name)` defines one, and `tifa.Hooks()` lists the names. Each function is written in C inside the engine and does the work of a hot function of React or emotion:

- **`__tifa_escape`** (v0.29.2): escapes text for HTML as React DOM does.
- **`__tifa_copy_props`** (v0.29.3): the loop of `createElement` and `cloneElement` that copies props.
- **`__tifa_start_tag` and `__tifa_end_tag`** (v0.29.10): the start tag and end tag of an element as React DOM's server renderer writes them.
- **`__tifa_murmur2__`** (v0.31.2): the hash of `@emotion/hash`.
- **`__tifa_random_bytes__` and `__tifa_async_context__`**: random bytes from Go, and the async context object.

Package `github.com/liustack/beastjs/fmt` gives a VM `fmt.printf`, `fmt.println`, `fmt.sprint` and `fmt.sprintf` of Go. See [What is built in and what is left out](built-in.md#the-fmt-package).

## Without Go

- **The `beastjs` command** (v0.31.0): runs a JavaScript file in this engine, set up as tifa sets it up, with `print`, `console.log` and a timeout and memory limit that hold. See [Run a JavaScript file with the beastjs command](../start/command.md).
