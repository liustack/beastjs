---
summary: 'How promises, async/await and top-level await run in a beastjs VM: promise jobs only run when the host runs them, RunUntilIdle and Await, Go functions that wait, why there is no setTimeout, and how to track unhandled rejections'
description: 'Run promises and async/await in Go with beastjs: RunUntilIdle, Await, async Go functions, top-level await in modules, and what to do without setTimeout.'
audience: app
order: 5
read_when:
  - A then callback or an await continuation never runs after Eval
  - Getting the result of an async function or a promise in Go
  - A library fails with setTimeout is not defined, or queueMicrotask is not defined
  - Calling a Go function that waits, such as a database or HTTP request, from async JavaScript
  - Finding promises that were rejected and never handled
---

# Run promises and async/await in Go

A beastjs VM runs promises and `async` functions, but it has **no event loop**. Nothing runs between your calls, and there are no timers. Promise callbacks wait in a queue inside the VM until your Go code runs them. This guide shows how, and what to do when a script wants a timer or has to wait for Go.

## Run the queued jobs

Code that follows an `await`, and the callbacks of `then`, `catch` and `finally`, are jobs in a queue. `Eval` runs the script and stops. `RunUntilIdle(ctx)` runs the jobs:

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

	_, err = vm.Eval(ctx, `
globalThis.log = [];
Promise.resolve(1).then((v) => log.push('then ' + v));
log.push('sync');
`)
	if err != nil {
		log.Fatal(err)
	}
	before, _ := vm.Eval(ctx, `log.join()`)
	fmt.Println("after Eval:        ", before)

	// The reaction waits in the VM's queue until you run it.
	if err := vm.RunUntilIdle(ctx); err != nil {
		log.Fatal(err)
	}
	after, _ := vm.Eval(ctx, `log.join()`)
	fmt.Println("after RunUntilIdle:", after)
}
```
```text
after Eval:         sync
after RunUntilIdle: sync,then 1
```

`RunUntilIdle` keeps going until no job is left and no async Go function is still in flight. A job that throws does not stop the others, and the first such exception is the error. Call it after any call that starts work, and in a pool after each render.

## Get the result of a promise

`Eval` of an expression that is a promise gives you the promise, as an `*beastjs.Object` that prints `{}`, not the value inside it. To wait for the value, get the promise as a `Value` and give it to `Await`. It runs the jobs until the promise settles and returns its value, and a rejection is the error:

```go
package main

import (
	"context"
	"fmt"
	"log"

	"github.com/liustack/beastjs"
)

// evalAsync runs a script that gives a promise, waits for it and returns
// the value it settles with, as a Go value.
func evalAsync(ctx context.Context, vm *beastjs.VM, js string) (any, error) {
	promise, err := vm.EvalValue(ctx, js)
	if err != nil {
		return nil, err
	}
	defer promise.Free()
	result, err := vm.Await(ctx, promise)
	if err != nil {
		return nil, err // a rejection comes back as the error
	}
	defer result.Free()
	return result.Any()
}

func main() {
	vm, err := beastjs.NewVM(nil)
	if err != nil {
		log.Fatal(err)
	}
	defer vm.Close()
	ctx := context.Background()

	// Eval on its own gives the promise, not its value.
	p, _ := vm.Eval(ctx, `(async () => 'done')()`)
	fmt.Printf("%T %v\n", p, p)

	fmt.Println(evalAsync(ctx, vm, `(async () => { await null; return {answer: 42} })()`))
	fmt.Println(evalAsync(ctx, vm, `(async () => { throw new TypeError('nope') })()`))
}
```
```text
*beastjs.Object {}
{"answer":42} <nil>
<nil> TypeError: nope
```

`Await` and `RunUntilIdle` are for the Go code that uses the VM. Inside a Go function that JavaScript called they return an error, because jobs never run in the middle of a script.

## Go functions that wait

A Go function that calls a database or an HTTP server would hold the whole VM. Make it with `beastjs.Async` instead. Each call from JavaScript runs your function on a goroutine of its own and gives the script a promise:

```go
vm.SetGlobal("lookup", beastjs.Async(func(ctx context.Context, key string) (string, error) {
	return fetchFromDatabase(ctx, key)
}))
```

```js
const row = await lookup('user:42')
```

The rules:

- **The function type** is `func(ctx context.Context, args...) (R, error)` or `func(ctx context.Context, args...) error`. Arguments convert to the types of the parameters, as for any Go function of `SetGlobal`, before your function starts. A `Value` parameter or result is an error.
- **Never touch the VM or any `Value` inside it.** The function runs while the VM's goroutine does other work. Pass what it needs as arguments.
- **An error rejects the promise.** A panic in the function rejects it with an `InternalError` and is raised again from the `Await` that applies the result.
- **`ctx` is cancelled** when the function returns, when the VM closes, and when a stop (a timeout or a cancelled context) ends a call into the VM. It does not carry the values of the context of the call: pass them as arguments.
- **A VM runs at most 1,024 such calls at once.** Past that, a call is rejected with a `RangeError`.
- **Time spent waiting is not counted by the timeout.** The deadline of the `ctx` you give to `Await`, `RunUntilIdle` or `EvalModule` counts all the time, so give it a deadline when a function might never return.

Nothing else is reachable from a script by this: JavaScript gets only what your function does.

## Top-level await in a module

`EvalModule(ctx, name, js)` runs an ES module to its end, waiting for top-level `await` and for the async Go functions it calls:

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

func main() {
	vm, err := beastjs.NewVM(nil)
	if err != nil {
		log.Fatal(err)
	}
	defer vm.Close()
	ctx := context.Background()

	err = vm.SetGlobal("shout", beastjs.Async(func(ctx context.Context, s string) (string, error) {
		return strings.ToUpper(s), nil
	}))
	if err != nil {
		log.Fatal(err)
	}

	// EvalModule runs a module to its end, top-level await included.
	err = vm.EvalModule(ctx, "main.mjs", `
const word = await shout('top-level await');
globalThis.result = word + '!';
`)
	result, _ := vm.Eval(ctx, `result`)
	fmt.Println(result, err)

	// An await that nothing can settle is an error, not a hang.
	err = vm.EvalModule(ctx, "stuck.mjs", `await new Promise(() => {})`)
	fmt.Println(err)
	fmt.Println(errors.Is(err, beastjs.ErrNeverSettles))
}
```
```text
TOP-LEVEL AWAIT! <nil>
beastjs: the module's top-level await is still pending and no job is left to run
true
```

A module can export values to other modules, but `EvalModule` returns only an error, so a module that hands a result to Go sets a global, as above. A top-level `await` that nothing can settle any more, with no job queued and no async Go function in flight, is an error that matches `beastjs.ErrNeverSettles`, not a hang. The same is true of `Await`.

## When a script wants setTimeout

`setTimeout`, `setInterval`, `setImmediate` and `queueMicrotask` do not exist in a VM (`typeof setTimeout` is `"undefined"`). A library that calls them at load time fails with a `ReferenceError`. You have two ways out.

**Leave it undefined** when a library uses a timer only in code that does not run on the server. A script that does reach one gets a `ReferenceError` that names it.

**Make one from a Go function.** A sleeping `Async` function and a few lines of JavaScript give you `setTimeout`, `clearTimeout` and `queueMicrotask`:

```go
package main

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/liustack/beastjs"
)

// A VM has no timers. This gives it setTimeout and clearTimeout made of one
// Go function that sleeps, which runs on its own goroutine and gives the
// script a promise.
const timers = `
(() => {
  const pending = new Set();
  let next = 1;
  globalThis.setTimeout = (fn, ms = 0, ...args) => {
    const id = next++;
    pending.add(id);
    sleep(ms).then(() => { if (pending.delete(id)) fn(...args); });
    return id;
  };
  globalThis.clearTimeout = (id) => { pending.delete(id); };
  globalThis.queueMicrotask = (fn) => { Promise.resolve().then(fn); };
})();
`

func main() {
	vm, err := beastjs.NewVM(nil)
	if err != nil {
		log.Fatal(err)
	}
	defer vm.Close()
	ctx := context.Background()

	err = vm.SetGlobal("sleep", beastjs.Async(func(ctx context.Context, ms int) error {
		select {
		case <-time.After(time.Duration(ms) * time.Millisecond):
			return nil
		case <-ctx.Done(): // the VM was closed, or a stop dropped the call
			return ctx.Err()
		}
	}))
	if err != nil {
		log.Fatal(err)
	}
	if _, err := vm.Eval(ctx, timers); err != nil {
		log.Fatal(err)
	}

	_, err = vm.Eval(ctx, `
globalThis.order = [];
setTimeout(() => order.push('50 ms'), 50);
setTimeout(() => order.push('10 ms'), 10);
const skipped = setTimeout(() => order.push('never'), 20);
clearTimeout(skipped);
queueMicrotask(() => order.push('microtask'));
order.push('script ends');
`)
	if err != nil {
		log.Fatal(err)
	}

	// Run the jobs and wait for the sleeps, until nothing is left.
	if err := vm.RunUntilIdle(ctx); err != nil {
		log.Fatal(err)
	}
	order, _ := vm.Eval(ctx, `order.join(', ')`)
	fmt.Println(order)
}
```
```text
script ends, microtask, 10 ms, 50 ms
```

`RunUntilIdle` waits for every sleep, so a script that sets a timeout of one hour keeps it waiting for an hour, unless the context you give it has a deadline. A cleared timer still sleeps until its time is up. Do not build `setInterval` this way: an interval never ends, and neither would `RunUntilIdle`.

## Find rejections nobody handled

A promise that is rejected with no `then`, `catch` or `await` to take the error does not fail any call. A VM keeps no record of it, unless you ask: set `Options.TrackRejections` to the most promises to keep (at most 1,024), and read them with `UnhandledRejections` after the script and its jobs have run.

```go
package main

import (
	"context"
	"fmt"
	"log"

	"github.com/liustack/beastjs"
)

func main() {
	// TrackRejections is how many unhandled rejections the VM keeps.
	vm, err := beastjs.NewVM(&beastjs.Options{TrackRejections: 16})
	if err != nil {
		log.Fatal(err)
	}
	defer vm.Close()
	ctx := context.Background()

	_, err = vm.Eval(ctx, `
Promise.reject(new Error('nobody handles this'));
Promise.reject(new Error('this one is handled')).catch(() => {});
`)
	if err != nil {
		log.Fatal(err)
	}
	if err := vm.RunUntilIdle(ctx); err != nil {
		log.Fatal(err)
	}

	reasons, dropped, err := vm.UnhandledRejections()
	if err != nil {
		log.Fatal(err)
	}
	for _, r := range reasons {
		fmt.Printf("unhandled: %s: %s\n", r.Name, r.Message)
	}
	fmt.Println("dropped:", dropped)
}
```
```text
unhandled: Error: nobody handles this
dropped: 0
```

Each reason is read as an `*Error`, with its texts cut to 8 KiB. `dropped` counts rejections that did not fit. Nothing is tracked when the option is 0.

## After a stop

A timeout, a cancel or running out of memory drops the jobs still queued and the async calls in flight, and the promises they would have settled stay pending. See [Timeouts and memory limits](timeouts-and-memory-limits.md#what-the-vm-is-good-for-afterwards).
