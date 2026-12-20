---
summary: 'How to run JavaScript on many goroutines with beastjs: one VM per goroutine at a time, a pool of VMs, compiling a bundle once and sharing the bytecode between VMs, and when to replace a VM'
description: 'Run JavaScript from many goroutines in Go: the rules for sharing VMs, a VM pool you can copy, and how to compile a bundle once and load it into every VM.'
audience: app
order: 7
read_when:
  - Calling JavaScript from an HTTP server or any program with many goroutines
  - A call panics with two goroutines used one VM at the same time
  - Loading a large bundle into many VMs takes too long or takes too much memory
  - Deciding how many VMs to keep and when to throw one away
---

# Run JavaScript on many goroutines with a VM pool

A VM runs one call at a time. A Go server handles many requests at once. The way to join the two is a **pool**: a set of VMs that goroutines borrow one at a time.

## The rules

- **One goroutine uses a VM at a time.** If a second goroutine calls into a VM that is running a call, that call panics with `two goroutines used one VM at the same time`, before it changes anything, and the first call goes on. Passing a VM from one goroutine to another between calls is fine.
- **VMs share nothing.** Each has its own globals and its own memory, so a script cannot see what another VM holds. A `Value` belongs to one VM, and giving it to another VM is an error. Pass data between VMs as Go values.
- **A VM is cheap to make but not free.** It takes about 280 KiB and, on an Apple M4, about 0.15 ms to make and close. Loading a large bundle into it costs much more than that, which is the reason to keep VMs and reuse them.
- **Several VMs run in parallel** on several cores, with no lock between them.
- **Things you share must be safe for concurrent use.** A `*beastjs.Builtin` and a `*beastjs.SharedBytecode` are shared by many VMs by design. A plain Go function you give to one VM can keep that VM's state, and nothing else may touch it.

## A pool you can copy

This pool compiles a bundle once, makes a fixed number of VMs from it and lends them out through a channel. A VM that had any error is thrown away and replaced, so no half-finished state is reused (see [Timeouts and memory limits](timeouts-and-memory-limits.md#what-the-vm-is-good-for-afterwards)):

```go
package main

import (
	"context"
	_ "embed"
	"fmt"
	"log"
	"sync"

	"github.com/liustack/beastjs"
)

//go:embed md.js
var bundle string

// Pool keeps ready VMs. A VM is used by one goroutine at a time: Render takes
// one out of the channel and puts it back when it is done.
type Pool struct {
	code *beastjs.SharedBytecode
	vms  chan *beastjs.VM
}

func NewPool(ctx context.Context, size int) (*Pool, error) {
	// Compile the bundle once, on a VM that is thrown away.
	compiler, err := beastjs.NewVM(nil)
	if err != nil {
		return nil, err
	}
	defer compiler.Close()
	code, err := compiler.Compile(ctx, "md.js", bundle)
	if err != nil {
		return nil, err
	}

	p := &Pool{code: code, vms: make(chan *beastjs.VM, size)}
	for range size {
		vm, err := p.newVM(ctx)
		if err != nil {
			return nil, err
		}
		p.vms <- vm
	}
	return p, nil
}

// newVM makes a VM that has run the bundle, from the shared bytecode.
func (p *Pool) newVM(ctx context.Context) (*beastjs.VM, error) {
	vm, err := beastjs.NewVM(nil)
	if err != nil {
		return nil, err
	}
	if _, err := vm.EvalBytecode(ctx, p.code); err != nil {
		vm.Close()
		return nil, err
	}
	return vm, nil
}

func (p *Pool) Render(ctx context.Context, markdown string) (string, error) {
	var vm *beastjs.VM
	select {
	case vm = <-p.vms: // waits until a VM is free
	case <-ctx.Done():
		return "", ctx.Err()
	}
	html, err := vm.Call(ctx, "renderMarkdown", markdown)
	if err != nil {
		// After any failure, throw the VM away and put a fresh one back.
		vm.Close()
		fresh, newErr := p.newVM(context.Background())
		if newErr != nil {
			log.Fatal(newErr)
		}
		vm = fresh
	}
	p.vms <- vm
	if err != nil {
		return "", err
	}
	return html.(string), nil
}

// Close frees every VM and the shared bytecode. Call it when no Render is running.
func (p *Pool) Close() {
	close(p.vms)
	for vm := range p.vms {
		vm.Close()
	}
	p.code.Close()
}

func main() {
	ctx := context.Background()
	pool, err := NewPool(ctx, 4)
	if err != nil {
		log.Fatal(err)
	}

	defer pool.Close()

	var wg sync.WaitGroup
	pages := make([]string, 8)
	for i := range pages {
		wg.Add(1)
		go func() {
			defer wg.Done()
			html, err := pool.Render(ctx, fmt.Sprintf("# Page %d", i))
			if err != nil {
				log.Print(err)
			}
			pages[i] = html
		}()
	}
	wg.Wait()
	for _, page := range pages {
		fmt.Print(page)
	}
}
```
```text
<h1>Page 0</h1>
<h1>Page 1</h1>
<h1>Page 2</h1>
<h1>Page 3</h1>
<h1>Page 4</h1>
<h1>Page 5</h1>
<h1>Page 6</h1>
<h1>Page 7</h1>
```

The channel does the waiting: when all VMs are busy, `Render` waits until one comes back, or until its context ends. A request that must not share state with the next one keeps no state in globals: pass the request in as arguments to `Call`, and return the result.

Three habits that keep a pool healthy:

- **Run the jobs before you hand the VM back.** If a script uses promises, call `RunUntilIdle` before the VM goes back to the pool, so a job does not run at the start of the next request. See [Promises and async/await](promises-and-async.md).
- **Collect between requests.** `vm.GC(ctx, beastjs.YoungGC)` frees what a render made, and runs `FinalizationRegistry` callbacks now and not at the start of the next call. Do a `FullGC` now and then. `ExampleVM_GC` on [pkg.go.dev](https://pkg.go.dev/github.com/liustack/beastjs) shows what tifa's pool does: a young collection after each render, a full one every 256 renders or when the VM grew, and a GC threshold set from what the VM keeps.
- **Replace a VM that grows.** After a full `GC`, `vm.MemorySize() - vm.MemoryFree()` is what the VM's live objects take. When it keeps climbing, a script is leaking into a global: close the VM and make a new one.

## Compile once, share the bytecode

Every VM that evaluates the same bundle parses and compiles it again. `Compile` does that once and gives you a `*beastjs.SharedBytecode`, which any VM can load with `EvalBytecode`:

```go
package main

import (
	"context"
	_ "embed"
	"fmt"
	"log"
	"time"

	"github.com/liustack/beastjs"
)

//go:embed md.js
var bundle string

func main() {
	ctx := context.Background()

	compiler, err := beastjs.NewVM(nil)
	if err != nil {
		log.Fatal(err)
	}
	code, err := compiler.Compile(ctx, "md.js", bundle)
	compiler.Close()
	if err != nil {
		log.Fatal(err)
	}
	defer code.Close()
	fmt.Println("bytecode:", code.Len(), "bytes for", len(bundle), "bytes of source")

	// Time how long a new VM takes to get the bundle ready, best of 20.
	best := func(load func(vm *beastjs.VM) error) time.Duration {
		fastest := time.Hour
		for range 20 {
			vm, err := beastjs.NewVM(nil)
			if err != nil {
				log.Fatal(err)
			}
			start := time.Now()
			if err := load(vm); err != nil {
				log.Fatal(err)
			}
			fastest = min(fastest, time.Since(start))
			vm.Close()
		}
		return fastest.Round(100 * time.Microsecond)
	}
	fmt.Println("from source:  ", best(func(vm *beastjs.VM) error {
		v, err := vm.EvalFileValue(ctx, "md.js", bundle)
		v.Free()
		return err
	}))
	fmt.Println("from bytecode:", best(func(vm *beastjs.VM) error {
		_, err := vm.EvalBytecode(ctx, code)
		return err
	}))
}
```
```text
bytecode: 285398 bytes for 61447 bytes of source
from source:   5.8ms
from bytecode: 2ms
```

Loading from bytecode skips the parser. The numbers above are from an Apple M4 and one 60 KB bundle: your bundle and machine will differ, so measure yours.

There is a second gain. The source text of every function (what `toString` returns) and the table that maps bytecode to line numbers stay in one copy for the whole process, outside the memory of each VM. They are not counted by `Options.MemoryLimit` or `MemorySize` either, so a pool of many VMs holds one copy of them and not one for each.

Rules for `SharedBytecode`:

- **Use it from any goroutine.** It is safe for many VMs on many goroutines to load the same one at once.
- **Close it when you are done.** The copy is freed when the last VM that loaded it has closed too. One that is never closed is freed after Go collects it, which may be much later.
- **`Compile` runs on a VM, inside its timeout,** but the result belongs to no VM. `CompileModule` compiles an ES module, which `EvalBytecode` then runs to its end as `EvalModule` does.
- **Never load bytecode you do not trust, and never across versions.** The bytecode is not checked as it loads, and its format belongs to the exact version of this module that made it. To store it on disk, save `code.Bytes()` with the module version (read it with `runtime/debug.ReadBuildInfo`) as part of the key, load it with `NewSharedBytecode`, and compile again after an upgrade.
