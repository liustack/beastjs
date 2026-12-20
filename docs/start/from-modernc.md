---
summary: 'What breaks and what changes in behaviour when moving a Go program from modernc.org/quickjs v0.25.0 to github.com/liustack/beastjs'
description: 'Move a Go program from modernc.org/quickjs to beastjs: the changes to make in your code and go.mod, and the behaviours that differ afterwards.'
read_when:
  - Moving a Go program from modernc.org/quickjs to github.com/liustack/beastjs
  - Checking which APIs or behaviours differ from modernc.org/quickjs v0.25.0
audience: app
order: 3
---

# Moving from modernc.org/quickjs

This page covers what a Go program that used `modernc.org/quickjs` v0.25.0 runs into when switching to `github.com/liustack/beastjs`.

## What to change in your code and go.mod

- **Import paths and package name.** `modernc.org/quickjs` becomes `github.com/liustack/beastjs`, and the package name changes from `quickjs` to `beastjs`. Its `intl` and `fmt` packages move with it. The engine is inside the module, so `modernc.org/libquickjs` leaves your `go.mod`.
- **Go version.** The module needs Go 1.26.6 or later, and stops a Go version it has not been checked with (see [upgrading.md](../internals/upgrading.md#moving-to-a-newer-go)), where `modernc.org/quickjs` v0.25.0 needs Go 1.26.
- **Six platforms only.** The module builds for linux, darwin and windows, on amd64 and arm64, only. A build for any other target stops with an error that names the supported ones ([details](../internals/architecture.md#platforms)).
- **No module loading, shell helpers or blocking.** `VM.SetModuleLoader`, `VM.SetDefaultModuleLoader` with `ModuleLoaderFunc` and `ModuleNormalizeFunc`, `VM.StdAddHelpers` (`console.log`, `print`, `performance.now`, `__loadScript`) and `VM.SetCanBlock` are gone. A module can import only a module the VM already has, such as itself by its name `<eval>`, and `Atomics.wait` always throws ([details](../internals/changes/go-api.md#no-module-loader-shell-helpers-or-setcanblock)).
- **A context on each call.** `Eval`, `EvalValue`, `Compile`, `Call`, `CallValue`, `Value.Call`, `Await` and the other methods that evaluate a script or call a function take a `context.Context` first, and the call stops when it ends. `Value.Get`, `Value.Set`, `Value.Any` and `MarshalJSON` take none, and the getters they run stop only at the eval timeout. Pass `context.Background()` where you passed nothing ([details](../reference/api.md#stopping-a-call)).
- **Go functions go through `SetGlobal`.** `VM.RegisterFunc(name, f, wantThis)` is `VM.SetGlobal(name, f)`, and `VM.RegisterHostFunc(name, fn)` is `VM.SetGlobal(name, func(args ...any) (any, error) { return fn(args) })`. A function whose last result is an `error` now throws that error when it is not nil, and otherwise returns the other results, where `RegisterFunc` returned them all in an array, the error as a string or null: a script that reads `const [v, err] = f()` must use `try` and `catch` instead. A function that wants `this` takes `beastjs.Args` and reads `Args.This`, as `func(a beastjs.Args) (beastjs.Value, error)` ([details](../reference/api.md#calling-go-from-javascript)).
- **Scripts and modules have their own methods.** `Eval` and `EvalValue` take no flags and run a script, and the constants `EvalGlobal` and `EvalModule` are gone. `VM.EvalModule(ctx, name, js)` runs a module to its end, its top-level `await` included, and returns what it throws. `Compile(ctx, name, js)` and `CompileModule` return a `*SharedBytecode`, which `EvalBytecode(ctx, b)` runs, and `SharedBytecode.Bytes` gives the bytes to store. `EvalBytecodeValue`, `EvalThis` and `EvalThisValue` are gone ([details](../reference/api.md#values-scripts-and-modules)).
- **Properties by name.** `Atom`, `NewAtom`, `Value.Property` and the methods `GetProperty`, `GetPropertyValue`, `SetProperty` and `SetPropertyValue` of `VM` and `Value` are gone: use `v.Get(name)`, `v.GetValue(name)` and `v.Set(name, x)`. `NewObjectValue` is `NewObject`, and `UndefinedValue` is the zero `beastjs.Value{}`, as the `this` of `Value.Call` for one.
- **Promises.** `ExecutePendingJobs` is `RunUntilIdle(ctx)`, which also waits for the `Async` functions in flight and returns only an error. `Value.Then` and `NewPromiseCapability` are gone: wait for a promise with `Await`, and settle one from Go with an `Async` function.
- **Bytes in `int64`, and no `Version`.** `SetGCThreshold` takes an `int64` and returns an error: `NoLimit` replaces `^uintptr(0)`, and any other negative number is an error. `Version` is gone: key stored bytecode by the version of the module, from `runtime/debug.ReadBuildInfo`, as bytecode loads only with the version that made it. `Unsupported` prints as `unsupported javascript type`.
- **Only a returned `Value` is yours to free.** A `Value` you pass to a method stays yours, and `fmt.Register` no longer frees the object it is given: pass the global object, not its `Dup` ([details](../reference/api.md#values-scripts-and-modules)).

## What behaves differently

- **Local time is UTC.** A script's local time is UTC in every VM, whatever `TZ` the process has. Name a zone to `Intl`, or give the VM one with `Options.TimeZone`, to show another one ([details](../internals/changes/time-and-intl.md#local-time-is-utc-in-every-vm)).
- **Intl in every locale.** Every VM has an `Intl` in every locale Chromium has, where `modernc.org/quickjs` formats en-US only. Programs embed the locale data and its notices, unless built with the tag `beastjs_nointl` ([details](../internals/changes/time-and-intl.md#intl-in-every-locale-chromium-has)).
- **A locale needs Intl.** In a build with the tag `beastjs_nointl`, `toLocaleString` and the other methods that take a locale or options throw a `TypeError` when given either, where `modernc.org/quickjs` ignored them and formatted in en-US.
- **A new VM has limits.** `NewVM` gives a VM a memory limit of 128 MiB and an eval timeout of 10 seconds (`DefaultMemoryLimit`, `DefaultTimeout`), where `modernc.org/quickjs` sets none. A program that needs more gives `NewVM` an `Options` with another `MemoryLimit` and `Timeout`, and `NoLimit` takes either off. `SetTimeout` changes the timeout later, and takes a duration above 0 or `NoLimit`.
- **Limits end the call.** The end of the `ctx` of a call, the eval timeout and running out of memory can no longer be caught by the script, through `catch`, promises, iterators or Go functions ([details](../internals/changes/uncatchable.md)).
- **Errors say more.** `errors.Is` with `ErrOutOfMemory`, `ErrInterrupted`, `ErrBroken` and `ErrClosed` tells why a call ended ([details](../reference/api.md#errors)). A string that cannot be converted comes back as an error rather than `""`. `Error()` of an `*Error` made in Go is `Name: Message` rather than empty ([details](../internals/changes/go-api.md#error-of-an-error-made-in-go)).
- **Numbers are `float64`.** A number from JavaScript given to `any`, as the result of `Eval` and `Call` or an argument of type `any`, is always a `float64`, as encoding/json gives it, where `modernc.org/quickjs` gave a whole number the engine kept as an integer as an `int`. A parameter of a Go function of another type converts by its type: a `func(n int)` takes `16` and `0.5 * 32` alike ([details](../reference/api.md#calling-go-from-javascript)).
- **Strings.** A Go string from JavaScript is always valid UTF-8, and invalid UTF-8 from Go becomes one U+FFFD per byte ([details](../internals/changes/go-api.md#valid-utf-8-for-lone-surrogates)).
- **Two goroutines on one VM panic.** A call that starts while another goroutine runs one in the VM panics with a message that says so, and the running call goes on. While JavaScript waits in a Go function, a call of another goroutine is not always caught, and what happens then is undefined. `modernc.org/quickjs` leaves this to the program.
- **Panics.** A panic in the engine itself, or a Go function that calls `runtime.Goexit`, leaves the VM good only for `Close` ([details](../internals/changes/uncatchable.md#a-panic-in-a-go-function)).
- **Endless recursion** throws a `RangeError` rather than killing the process ([details](../internals/changes/errors-and-stacks.md#endless-recursion-throws-rangeerror)).
- **Another engine.** The engine is C compiled to Go assembly, where it was QuickJS translated to Go. Scripts give the same results, recursion is bounded by a count of calls (5000 by default, 10000 at most) and JSON nests 2000 levels at most ([details](../internals/changes/c-engine.md)).
- **No std, os or Worker in the engine.** The engine leaves out the parts of QuickJS's shell that the Go API never reached: it has no `js_init_module_std`, `js_init_module_os`, `js_std_loop` or `js_std_init_handlers`. The bytecode of modules works as before, and a program is a few hundred KB smaller ([details](../internals/changes/trimmed.md)).

## What is new

Everything the Go API has beyond `NewVM`, `Eval`, `Call` and `Value` is in [api.md](../reference/api.md), with the release each function came in.

The [changelog](../../CHANGELOG.md) has every change of each release.
