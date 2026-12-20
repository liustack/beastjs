---
summary: 'How to run untrusted JavaScript in a Go program with beastjs: what a script can reach (only what you give it), the timeout, memory, stack and string limits, what stays your job in the Go functions you hand over, and how to isolate users from each other'
description: 'Run untrusted or user-written JavaScript safely in Go with beastjs: no file, network or process access, limits that hold, and how to hand scripts Go functions.'
audience: app
order: 8
read_when:
  - Running scripts that users, customers or plugins wrote, such as rules, templates or formulas
  - Asking what a script can reach in a beastjs VM, and whether it can read files or open a network connection
  - A script has an endless loop, a regular expression that never ends or a memory bomb
  - Deciding how to isolate one user's script from another's
---

# Run untrusted JavaScript safely in Go

Letting users write a rule, a template or a formula in JavaScript is easy to offer and hard to make safe in most runtimes. A beastjs VM starts from a closed room: **a script can use only what the engine has built in and what you hand it through the Go API.** There is no file system, no network, no timer, no process and no `require`, so none of them has to be switched off.

## What a script can reach

The sample runs nine scripts, some hostile, in a VM with a 300 ms timeout and a 32 MiB memory limit:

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

// run runs one untrusted script in a VM of its own, and says how it ended.
func run(name, script string) {
	vm, err := beastjs.NewVM(&beastjs.Options{
		Timeout:     300 * time.Millisecond,
		MemoryLimit: 32 << 20,
	})
	if err != nil {
		log.Fatal(err)
	}
	defer vm.Close()

	// The one thing the script is given: emit, which refuses long strings.
	err = vm.SetGlobal("emit", func(a beastjs.Args) (beastjs.Value, error) {
		if n, ok := a.StringLen(0); !ok || n > 1000 {
			return beastjs.Value{}, &beastjs.Error{Name: "RangeError", Message: "emit takes a string of at most 1000 units"}
		}
		s, _ := a.String(0)
		fmt.Printf("  emit: %q\n", s)
		return beastjs.Value{}, nil
	})
	if err != nil {
		log.Fatal(err)
	}

	v, err := vm.Eval(context.Background(), script)
	switch {
	case errors.Is(err, beastjs.ErrInterrupted):
		fmt.Printf("%-18s stopped by the timeout\n", name)
	case errors.Is(err, beastjs.ErrOutOfMemory):
		fmt.Printf("%-18s stopped at the memory limit\n", name)
	case err != nil:
		fmt.Printf("%-18s threw %v\n", name, err)
	default:
		fmt.Printf("%-18s returned %v\n", name, v)
	}
}

func main() {
	run("endless loop", `try { for (;;) {} } catch (e) {}`)
	run("memory bomb", `const keep = []; for (;;) keep.push(new Array(1000).fill(1))`)
	run("regexp bomb", `/(a+)+$/.test('a'.repeat(40) + 'b')`)
	run("huge string", `'x'.repeat(2 ** 30)`)
	run("endless recursion", `function f() { return f() } f()`)
	run("block a thread", `Atomics.wait(new Int32Array(new SharedArrayBuffer(4)), 0, 0)`)
	run("reach the host", `[typeof require, typeof process, typeof fetch, typeof fs, typeof WebAssembly, typeof setTimeout].join()`)
	run("misuse emit", `emit('x'.repeat(5000))`)
	run("use emit", `emit('hello from the script')`)
}
```
```text
endless loop       stopped by the timeout
memory bomb        stopped at the memory limit
regexp bomb        stopped by the timeout
huge string        threw RangeError: string too long
endless recursion  threw RangeError: Maximum call stack size exceeded
block a thread     threw TypeError: cannot block in this thread
reach the host     returned undefined,undefined,undefined,undefined,undefined,undefined
misuse emit        threw RangeError: emit takes a string of at most 1000 units
  emit: "hello from the script"
use emit           returned undefined
```

- **Nothing outside the VM.** `require`, `process`, `fetch`, `setTimeout` and `WebAssembly` do not exist. The script cannot read memory of your Go program, and a VM cannot see another VM.
- **Time and memory end the call**, however the script is written: an endless loop, a regular expression that backtracks without end and an allocation loop all stop at the limit, and no `catch` or `finally` of the script runs afterwards. See [Timeouts and memory limits](timeouts-and-memory-limits.md).
- **Runaway recursion** throws a `RangeError` at a fixed depth (`Options.StackDepth`, 5000 by default).
- **A string or an array that is too large** throws a `RangeError` or ends as out of memory.
- **A thread cannot be blocked.** `Atomics.wait` throws instead of waiting.
- **`eval` and `new Function` exist.** They run JavaScript inside the same VM, with the same limits, and give the script nothing more.

What the script can do is use time and memory up to the limits, read what you put on the global object, and call the Go functions you gave it. Plan for those three.

## Limits to set

The defaults, 10 seconds and 128 MiB, suit a server render. For user scripts set lower ones in `Options`:

```go
vm, err := beastjs.NewVM(&beastjs.Options{
	Timeout:     200 * time.Millisecond,
	MemoryLimit: 16 << 20,
	StackDepth:  500,
})
```

Give the call a `context` too, with the deadline of the request it serves: the call ends at the earlier of the two. After any stop, close the VM and make a new one (see [what the VM is good for afterwards](timeouts-and-memory-limits.md#what-the-vm-is-good-for-afterwards)).

The memory limit counts what the VM holds. Memory your own Go functions allocate is yours to bound.

## The Go functions you hand over

Every function you give a script is a door out of the VM, and the script can call it with any arguments, as often as it likes, until the timeout. Treat its arguments like input from the internet:

- **Check the arguments.** An ordinary Go function (see [Call Go functions from JavaScript](calling-go-from-javascript.md)) is called only when the arguments convert to its parameter types, and a wrong call throws a `TypeError` in the script. A function made with `func(Args) (Value, error)` converts nothing: check `ok` on every `Number`, `String` and `Bool`.
- **Cap sizes.** `Args.StringLen(i)` reads the length of a string without copying it, so a function can refuse a long one first, as `emit` does above. Cap what you return too.
- **Give the least.** A function that reads one record by key is safer than one that runs a query. A function made for one tenant should close over that tenant's data, not look it up from an argument.
- **Watch the time.** A Go function that blocks is not cut short by the timeout. Make anything that waits with `beastjs.Async` and give it a deadline (see [Promises and async/await](promises-and-async.md)).
- **A panic in a Go function** goes up to your Go code and is not seen by the script. `recover` it where you call `Eval`.

Values you put on the global object are readable by the script. Do not put secrets there.

## Keep users apart

A VM keeps what a script leaves: globals, and even changes to `Object.prototype`. So:

- Give each user, each tenant or each untrusted script its own VM, and never run two parties in one.
- When a VM is reused for the same party, make sure its scripts do not depend on state a stop could leave half finished.
- Never load bytecode from a user. Bytecode is not checked as it loads: only `Compile` your own source (see [Many VMs at once](many-vms-and-pools.md#compile-once-share-the-bytecode)).

## Defence in depth

The engine promises that a limit holds and that a script reaches nothing you did not give it. Run the Go process itself with the least it needs as well, such as an unprivileged user, a container, or a memory limit from your system, so a mistake in your own Go functions or a fault in any layer costs little. Report a script that gets out of its VM, goes past a limit or crashes the process by the [security policy](https://github.com/liustack/beastjs/security/policy).
