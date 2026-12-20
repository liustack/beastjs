---
summary: 'How to stop a script that loops or uses too much memory in beastjs: the default timeout and memory limit, Options, context cancel, how to tell a stop from a thrown error, and what the VM is good for afterwards'
description: 'Set a timeout and a memory limit for JavaScript in Go with beastjs, cancel a running script with a context, and tell a timeout from a thrown error.'
audience: app
order: 3
read_when:
  - A script loops forever, runs too long or uses too much memory and the Go program must not hang
  - Setting a timeout, a deadline or a memory limit for JavaScript
  - Telling a timeout or out-of-memory error from an exception the script threw
  - Asking whether a VM can be reused after a timeout
---

# Set a timeout and a memory limit for JavaScript in Go

A script can loop forever or fill memory, and a Go program that runs scripts it did not write must survive that. Every VM has two limits, and both are on from the start:

| Limit | Default | What ends |
| --- | --- | --- |
| Timeout | 10 seconds | Each outermost call into the VM: `Eval`, `Call`, `EvalModule`, `RunUntilIdle` and the rest |
| Memory limit | 128 MiB | The whole VM |

When a script goes past a limit, the call ends with an error, **whatever the script does**: a `catch`, a `finally`, a promise handler or a Go function the script calls does not get to run on. This is why the limits are safe to rely on with untrusted code.

## Change the limits

Set them in `Options` when you make the VM. `beastjs.NoLimit` takes a limit off.

```go
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/liustack/beastjs"
)

func main() {
	vm, err := beastjs.NewVM(&beastjs.Options{
		Timeout:     200 * time.Millisecond, // for each call, default 10 s
		MemoryLimit: 32 << 20,               // bytes for the whole VM, default 128 MiB
	})
	if err != nil {
		log.Fatal(err)
	}
	defer vm.Close()
	ctx := context.Background()

	scripts := []string{
		`try { for (;;) {} } catch (e) { 'caught it' } finally { globalThis.cleanedUp = true }`,
		`try { const keep = []; for (;;) keep.push(new Array(1000).fill(1)) } catch (e) { 'caught it' }`,
		`throw new Error('interrupted')`,
	}
	for _, js := range scripts {
		_, err := vm.Eval(ctx, js)
		switch {
		case errors.Is(err, beastjs.ErrInterrupted):
			fmt.Println("stopped:", err)
		case errors.Is(err, beastjs.ErrOutOfMemory):
			fmt.Println("out of memory:", err)
		case err != nil:
			fmt.Println("the script threw:", err)
		}
	}

	// The VM takes the next call. What the stopped script left behind stays
	// as it was: its finally block never ran.
	v, err := vm.Eval(ctx, `typeof cleanedUp`)
	fmt.Println(v, err)
}
```
```text
stopped: InternalError: interrupted
out of memory: InternalError: out of memory
the script threw: Error: interrupted
undefined <nil>
```

- `Timeout` counts from the start of each outermost call, on the monotonic clock. The Go functions a script calls count too. A call that a Go function makes back into the same VM shares the time left to the call that runs it.
- `MemoryLimit` is in bytes and counts what the VM takes, as `vm.MemorySize()` reports it. The least is 128 KiB, and a limit that does not make sense is an error from `NewVM` that says what to give.
- `vm.SetTimeout(d)` changes the timeout for the calls after it, such as to what is left of a request's time. It takes a duration above 0 or `NoLimit`, and returns an error for 0, so a budget that is used up never turns into the default.
- `Options.StackDepth` sets how deep calls may nest: 5000 by default, 10000 at most. A deeper recursion is not a stop. It throws a `RangeError` that the script can catch.

## Cancel a call with a context

Every method that runs JavaScript takes a `context.Context` first. The call ends at the earlier of the context's deadline and the timeout, or as soon as the context is canceled, from any goroutine:

```go
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/liustack/beastjs"
)

func main() {
	vm, err := beastjs.NewVM(nil)
	if err != nil {
		log.Fatal(err)
	}
	defer vm.Close()

	// A deadline ends the call as the timeout does, if it comes first.
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	_, err = vm.Eval(ctx, `for (;;) {}`)
	fmt.Println(err, errors.Is(err, context.DeadlineExceeded), errors.Is(err, beastjs.ErrInterrupted))

	// Another goroutine can cancel a call that is running.
	ctx2, cancel2 := context.WithCancel(context.Background())
	go func() {
		time.Sleep(100 * time.Millisecond)
		cancel2()
	}()
	_, err = vm.Eval(ctx2, `for (;;) {}`)
	fmt.Println(err, errors.Is(err, context.Canceled), errors.Is(err, beastjs.ErrInterrupted))

	// A context that is done already runs nothing.
	_, err = vm.Eval(ctx2, `globalThis.ran = true`)
	ran, _ := vm.Eval(context.Background(), `typeof ran`)
	fmt.Println(err, ran)
}
```
```text
InternalError: interrupted true true
InternalError: interrupted true true
InternalError: interrupted undefined
```

A context that is already done runs no JavaScript at all. A context that ends after the call returned stops nothing. `context.Background()` costs nothing.

## Tell what ended the call

Use `errors.Is` on the error, not the text. The error of a stop says `InternalError: interrupted`, but a script can throw an `Error` with the same words, so only `errors.Is` is reliable: nothing a script throws matches these.

| Check | What happened |
| --- | --- |
| `errors.Is(err, beastjs.ErrInterrupted)` | A stop: the timeout, or the context ended |
| `errors.Is(err, context.DeadlineExceeded)` | The timeout, or the deadline of the context |
| `errors.Is(err, context.Canceled)` | The context was canceled |
| `errors.Is(err, beastjs.ErrOutOfMemory)` | The VM would have gone past its memory limit |
| `errors.Is(err, beastjs.ErrBroken)` | The VM is good only for `Close` (see below) |
| `errors.Is(err, beastjs.ErrClosed)` | The VM is closed |
| `errors.As(err, &e)` with `e *beastjs.Error` | An exception: see [Errors and stack traces](errors-and-stack-traces.md) |

## What the VM is good for afterwards

After a timeout, a cancel or running out of memory, the VM takes more calls, and `Close` frees all it holds. Two things stay as the stop left them:

- **What the script left half done.** A `finally` that the stop skipped never runs, so a counter it would have put back keeps its value, and a cache the script was filling stays half full. A promise a script kept in a variable while it was pending stays pending for good. If your scripts keep such state, close the VM at the first stop and make a new one. tifa closes a VM after any failed render.
- **Work in flight.** The promise jobs still queued are dropped, and so are the calls of `Async` functions in flight. The promises they would have settled stay pending.

If the error also matches `ErrBroken`, the VM is good only for `Close`. That happens when a script did not stop in time after being asked to, or when the engine itself failed. Close the VM and make a new one.

## What a limit cannot interrupt

A timeout stops JavaScript, so it is checked while JavaScript runs. A Go function you gave the VM that blocks, for a request or a sleep, holds the call until it returns. Make such a function with `beastjs.Async` (see [Promises and async/await](promises-and-async.md)), and the time spent waiting for it is not counted by the timeout, while a context deadline still bounds it.
