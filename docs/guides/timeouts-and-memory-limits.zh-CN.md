---
summary: '怎样在 beastjs 里停住死循环或占内存太多的脚本：默认的超时和内存上限，Options，用 context 取消，怎样区分被停止和抛出的错误，以及停止之后 VM 还能做什么'
description: '用 beastjs 给 Go 里的 JavaScript 设置超时和内存上限，用 context 取消正在运行的脚本，并区分超时和脚本抛出的错误。'
audience: app
order: 3
translatedFrom: 56d13c76410b
read_when:
  - 脚本死循环、运行太久或占内存太多，而 Go 程序不能被拖住
  - 给 JavaScript 设置超时、截止时间或内存上限
  - 要把超时或内存不足的错误和脚本自己抛出的异常区分开
  - 想知道超时之后 VM 还能不能继续用
---

# 给 Go 里的 JavaScript 设置超时和内存上限 {#set-a-timeout-and-a-memory-limit-for-javascript-in-go}

脚本可能死循环，也可能把内存占满，而运行别人写的脚本的 Go 程序必须扛得住。每个 VM 有两个上限，一开始就是开着的：

| 上限 | 默认值 | 作用范围 |
| --- | --- | --- |
| 超时 | 10 秒 | 每一次最外层的调用：`Eval`、`Call`、`EvalModule`、`RunUntilIdle` 等等 |
| 内存上限 | 128 MiB | 整个 VM |

脚本超过上限时，调用以错误结束，**不管脚本做了什么**：`catch`、`finally`、promise 处理函数和脚本调用的 Go 函数都不会再运行。正因如此，运行不可信代码时可以放心依赖这两个上限。

## 修改上限 {#change-the-limits}

创建 VM 时在 `Options` 里设置。`beastjs.NoLimit` 表示去掉这个上限。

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

- `Timeout` 从每次最外层调用开始算，用的是单调时钟。脚本调用的 Go 函数所花的时间也算在内。Go 函数回头调用同一个 VM 时，这个调用和启动它的那次调用共用剩下的时间。
- `MemoryLimit` 的单位是字节，数的是 VM 占用的内存，和 `vm.MemorySize()` 报告的一致。最小是 128 KiB，不合理的上限会让 `NewVM` 返回错误，并说明该给多少。
- `vm.SetTimeout(d)` 修改之后的调用的超时，比如改成一个请求剩下的时间。它接受大于 0 的时长或 `NoLimit`，传 0 会返回错误，所以用完的预算不会悄悄变成默认值。
- `Options.StackDepth` 设置调用最多嵌套多深：默认 5000，最大 10000。更深的递归不算停止，它抛出一个脚本能捕获的 `RangeError`。

## 用 context 取消调用 {#cancel-a-call-with-a-context}

每个运行 JavaScript 的方法，第一个参数都是 `context.Context`。调用在 context 的截止时间和超时中较早的那个到来时结束，或者在 context 被取消时立刻结束，取消可以来自任何 goroutine：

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

已经结束的 context 完全不会运行任何 JavaScript。在调用返回之后才结束的 context 什么也不会停止。`context.Background()` 没有任何开销。

## 判断是什么结束了调用 {#tell-what-ended-the-call}

对 error 用 `errors.Is`，不要比较文字。停止的错误写着 `InternalError: interrupted`，但脚本也能抛出文字相同的 `Error`，所以只有 `errors.Is` 可靠：脚本抛出的任何东西都不会匹配下面这些。

| 检查 | 发生了什么 |
| --- | --- |
| `errors.Is(err, beastjs.ErrInterrupted)` | 被停止：超时，或者 context 结束 |
| `errors.Is(err, context.DeadlineExceeded)` | 超时，或者 context 的截止时间到了 |
| `errors.Is(err, context.Canceled)` | context 被取消 |
| `errors.Is(err, beastjs.ErrOutOfMemory)` | VM 本来要超过它的内存上限 |
| `errors.Is(err, beastjs.ErrBroken)` | VM 只剩 `Close` 可用（见下文） |
| `errors.Is(err, beastjs.ErrClosed)` | VM 已经关闭 |
| `errors.As(err, &e)`，`e` 是 `*beastjs.Error` | 一个异常：见[错误和调用栈](errors-and-stack-traces.zh-CN.md) |

## 停止之后 VM 还能做什么 {#what-the-vm-is-good-for-afterwards}

超时、取消或内存不足之后，VM 还能接受新的调用，`Close` 也能释放它占用的全部内存。有两样东西保持被停止时的样子：

- **脚本做到一半的事。** 被停止跳过的 `finally` 永远不会运行，所以它本来要还原的计数器保持原值，脚本正在填的缓存也停在填了一半的状态。脚本放在变量里、还在等待中的 promise，会永远等待下去。如果你的脚本会保留这类状态，就在第一次停止时关掉这个 VM，再做一个新的。tifa 在任何一次渲染失败之后都会关掉 VM。
- **还在进行的工作。** 队列里还没运行的 promise 任务会被丢掉，进行中的 `Async` 函数调用也一样。它们本来要完成的 promise 会永远等待下去。

如果错误同时匹配 `ErrBroken`，VM 就只剩 `Close` 可用。这发生在脚本被要求停下却没有及时停下的时候，或者引擎自己出了故障的时候。关掉这个 VM，再做一个新的。

## 上限打断不了什么 {#what-a-limit-cannot-interrupt}

超时停住的是 JavaScript，所以它在 JavaScript 运行时检查。你交给 VM 的 Go 函数如果阻塞（比如等一个请求或睡眠），调用会一直等到它返回。把这样的函数做成 `beastjs.Async`（见 [Promise 和 async/await](promises-and-async.zh-CN.md)），等它的时间就不算在超时里，而 context 的截止时间仍然管得住它。
