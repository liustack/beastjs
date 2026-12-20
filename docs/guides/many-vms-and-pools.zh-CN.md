---
summary: '怎样用 beastjs 在很多 goroutine 上运行 JavaScript：同一时刻一个 goroutine 用一个 VM，VM 池，只编译一次打包文件并在 VM 之间共享字节码，以及什么时候换掉一个 VM'
description: '在 Go 里从很多 goroutine 运行 JavaScript：共用 VM 的规则，一个可以抄的 VM 池，以及只编译一次再加载到每个 VM。'
audience: app
order: 7
translatedFrom: 8aa82b9f7481
read_when:
  - 要从 HTTP 服务器或任何有很多 goroutine 的程序里调用 JavaScript
  - 调用 panic，信息是 two goroutines used one VM at the same time
  - 把大的打包文件加载进很多 VM，花的时间太长或占的内存太多
  - 想决定留多少个 VM，以及什么时候丢掉一个
---

# 用 VM 池在很多 goroutine 上运行 JavaScript {#run-javascript-on-many-goroutines-with-a-vm-pool}

一个 VM 同一时刻只运行一个调用。Go 服务器却要同时处理很多请求。把两者接起来的办法是**池**：一组 VM，goroutine 一次借一个。

## 规则 {#the-rules}

- **同一时刻只有一个 goroutine 用一个 VM。** 如果第二个 goroutine 调用一个正在运行调用的 VM，这个调用会在改动任何东西之前 panic，信息是 `two goroutines used one VM at the same time`，第一个调用继续。在两次调用之间把 VM 从一个 goroutine 交给另一个是可以的。
- **VM 之间什么都不共享。** 每个 VM 有自己的全局变量和自己的内存，所以脚本看不到别的 VM 里的东西。`Value` 属于一个 VM，把它交给另一个 VM 是错误。在 VM 之间传数据，用 Go 值。
- **做一个 VM 很便宜，但不是免费的。** 它占约 280 KiB，在 Apple M4 上做出来再关掉大约要 0.15 ms。把大的打包文件加载进去花的时间比这多得多，这就是要留住 VM、反复使用的原因。
- **多个 VM 可以在多个核上并行运行**，它们之间没有锁。
- **你共享的东西必须能被并发使用。** `*beastjs.Builtin` 和 `*beastjs.SharedBytecode` 本来就设计成让很多 VM 共用。你交给某一个 VM 的普通 Go 函数可以保存那个 VM 的状态，别的东西都不能碰它。

## 一个可以直接抄的池 {#a-pool-you-can-copy}

这个池只编译一次打包文件，用它做出固定数量的 VM，再通过 channel 借出去。出过任何错误的 VM 都会被丢掉并换一个新的，所以不会重复使用做了一半的状态（见[超时和内存上限](timeouts-and-memory-limits.zh-CN.md#what-the-vm-is-good-for-afterwards)）：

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

等待由 channel 完成：所有 VM 都忙时，`Render` 会等到有一个回来，或者等到它的 context 结束。需要和下一个请求隔离的请求，不要在全局变量里留状态：把请求作为参数传给 `Call`，再把结果返回出来。

三个让池保持健康的习惯：

- **在把 VM 还回去之前，先运行任务。** 如果脚本用了 promise，在 VM 回到池里之前调用 `RunUntilIdle`，这样任务不会在下一个请求开头才运行。见 [Promise 和 async/await](promises-and-async.zh-CN.md)。
- **在请求之间做垃圾回收。** `vm.GC(ctx, beastjs.YoungGC)` 释放一次渲染做出来的东西，并且现在就运行 `FinalizationRegistry` 的回调，而不是等到下一个调用开头。时不时做一次 `FullGC`。[pkg.go.dev](https://pkg.go.dev/github.com/liustack/beastjs) 上的 `ExampleVM_GC` 展示了 tifa 的池怎么做：每次渲染之后做一次年轻代回收，每 256 次渲染或者 VM 变大时做一次完整回收，并按 VM 保留的内存设置 GC 阈值。
- **换掉越长越大的 VM。** 完整的 `GC` 之后，`vm.MemorySize() - vm.MemoryFree()` 是 VM 里存活对象占的内存。它一直往上涨，说明有脚本在往全局变量里泄漏：关掉这个 VM，做一个新的。

## 只编译一次，共享字节码 {#compile-once-share-the-bytecode}

每个运行同一个打包文件的 VM 都要把它重新解析、重新编译一遍。`Compile` 只做一次，给你一个 `*beastjs.SharedBytecode`，任何 VM 都可以用 `EvalBytecode` 加载它：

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
from source:   5.9ms
from bytecode: 2.1ms
```

从字节码加载可以跳过解析。上面的数字来自 Apple M4 和一个 60 KB 的打包文件：你的打包文件和机器会不同，请自己测一下。

还有第二个好处。每个函数的源码文本（`toString` 返回的内容）和把字节码对应到行号的表，整个进程里只保存一份，放在每个 VM 的内存之外。`Options.MemoryLimit` 和 `MemorySize` 也不计入它们，所以有很多 VM 的池只有一份，而不是每个 VM 一份。

`SharedBytecode` 的规则：

- **可以从任何 goroutine 使用。** 很多 goroutine 上的很多 VM 同时加载同一个是安全的。
- **用完要关。** 最后一个加载过它的 VM 也关闭之后，那份内存才会释放。一直没关的，会在 Go 回收它之后释放，那可能晚得多。
- **`Compile` 在某个 VM 上运行，受它的超时限制**，但结果不属于任何 VM。`CompileModule` 编译 ES 模块，`EvalBytecode` 之后像 `EvalModule` 那样把它运行到结束。
- **永远不要加载不可信的字节码，也不要跨版本加载。** 字节码加载时不做检查，它的格式属于生成它的那个确切的模块版本。想存到磁盘上，就把 `code.Bytes()` 连同模块版本（用 `runtime/debug.ReadBuildInfo` 读取）一起作为键保存，用 `NewSharedBytecode` 加载，升级之后重新编译。
