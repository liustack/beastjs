---
summary: 'beastjs 的 VM 里 promise、async/await 和顶层 await 怎样运行：promise 任务只在宿主运行它们时才运行，RunUntilIdle 和 Await，会等待的 Go 函数，为什么没有 setTimeout，以及怎样记录没人处理的拒绝'
description: '用 beastjs 在 Go 里运行 promise 和 async/await：RunUntilIdle、Await，以及没有 setTimeout 的做法。'
audience: app
order: 5
translatedFrom: 324913abe2fe
read_when:
  - Eval 之后，then 回调或 await 后面的代码一直不运行
  - 想在 Go 里拿到 async 函数或 promise 的结果
  - 某个库报错 setTimeout is not defined 或 queueMicrotask is not defined
  - 要在 async JavaScript 里调用会等待的 Go 函数，比如查数据库或发 HTTP 请求
  - 想找出被拒绝却没有人处理的 promise
---

# 在 Go 里运行 Promise 和 async/await {#run-promises-and-asyncawait-in-go}

beastjs 的 VM 能运行 promise 和 `async` 函数，但它**没有事件循环**。两次调用之间什么都不会运行，也没有定时器。promise 的回调在 VM 内部的队列里等着，直到你的 Go 代码去运行它们。本文讲怎么做，以及脚本想用定时器或者要等 Go 时该怎么办。

## 运行排队的任务 {#run-the-queued-jobs}

`await` 后面的代码，以及 `then`、`catch` 和 `finally` 的回调，都是队列里的任务。`Eval` 运行完脚本就停下。`RunUntilIdle(ctx)` 去运行这些任务：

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

`RunUntilIdle` 一直运行，直到没有任务了，也没有异步的 Go 函数还在进行。一个任务抛出异常不会停住其他任务，第一个这样的异常就是返回的 error。在任何会启动工作的调用之后都要调用它，在池里则是每次渲染之后。

## 拿到 promise 的结果 {#get-the-result-of-a-promise}

对一个值是 promise 的表达式调用 `Eval`，得到的是 promise 本身，也就是打印出来是 `{}` 的 `*beastjs.Object`，不是里面的值。想等到那个值，就把 promise 作为 `Value` 取出来，交给 `Await`。它会运行任务直到 promise 完成，并返回它的值，被拒绝则是 error：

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

`Await` 和 `RunUntilIdle` 是给使用 VM 的 Go 代码用的。在 JavaScript 调用的 Go 函数里调用它们会返回 error，因为任务从不在脚本中途运行。

## 会等待的 Go 函数 {#go-functions-that-wait}

调用数据库或 HTTP 服务器的 Go 函数会占住整个 VM。改用 `beastjs.Async` 来做。JavaScript 每次调用，你的函数都在自己的 goroutine 上运行，脚本拿到的是一个 promise：

```go
vm.SetGlobal("lookup", beastjs.Async(func(ctx context.Context, key string) (string, error) {
	return fetchFromDatabase(ctx, key)
}))
```

```js
const row = await lookup('user:42')
```

规则如下：

- **函数类型**是 `func(ctx context.Context, args...) (R, error)` 或 `func(ctx context.Context, args...) error`。参数在你的函数启动之前，按形参类型转换，和 `SetGlobal` 的其他 Go 函数一样。形参或结果是 `Value` 会报错。
- **绝不要在里面碰 VM 或 VM 里的任何 `Value`。** 这个函数运行的同时，VM 所在的 goroutine 还在做别的事。需要什么就用参数传进去。
- **返回 error 会拒绝这个 promise。** 函数里的 panic 会用 `InternalError` 拒绝它，并从应用这个结果的 `Await` 里再次抛出。
- **`ctx` 会被取消**：函数返回时、VM 关闭时，以及停止（超时或 context 被取消）结束了对 VM 的调用时。它不带调用方 context 里的值：把需要的值作为参数传进去。
- **一个 VM 同时最多运行 1024 个这样的调用。** 超出的调用会被 `RangeError` 拒绝。
- **等待的时间不算在超时里。** 你给 `Await`、`RunUntilIdle` 或 `EvalModule` 的 `ctx` 的截止时间则把所有时间都算进去，所以函数可能永远不返回时，给它一个截止时间。

脚本通过它碰不到别的东西：JavaScript 只能得到你的函数做的事。

## 模块里的顶层 await {#top-level-await-in-a-module}

`EvalModule(ctx, name, js)` 把 ES 模块运行到结束，会等待顶层 `await` 和它调用的异步 Go 函数：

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

模块可以向其他模块导出值，但 `EvalModule` 只返回 error，所以要把结果交给 Go 的模块，就像上面那样设置一个全局变量。顶层 `await` 如果已经没有任何东西能让它完成，也就是没有排队的任务，也没有进行中的异步 Go 函数，就会得到一个匹配 `beastjs.ErrNeverSettles` 的 error，而不是卡住。`Await` 也是如此。

## 脚本想用 setTimeout 的时候 {#when-a-script-wants-settimeout}

VM 里没有 `setTimeout`、`setInterval`、`setImmediate` 和 `queueMicrotask`（`typeof setTimeout` 是 `"undefined"`）。在加载时就调用它们的库会以 `ReferenceError` 失败。有两条出路。

**不管它**：库只在服务器上不会运行的代码里用定时器时，就让它保持未定义。真的碰到定时器的脚本会得到点名它的 `ReferenceError`。

**用 Go 函数做一个。** 一个会睡眠的 `Async` 函数加几行 JavaScript，就能得到 `setTimeout`、`clearTimeout` 和 `queueMicrotask`：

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

`RunUntilIdle` 会等每一次睡眠结束，所以一个设了一小时的 timeout 的脚本会让它等一小时，除非你给它的 context 有截止时间。被清掉的定时器仍然会睡到时间用完。不要这样做 `setInterval`：interval 永远不会结束，`RunUntilIdle` 也就永远不会返回。

## 找出没人处理的拒绝 {#find-rejections-nobody-handled}

一个 promise 被拒绝，却没有 `then`、`catch` 或 `await` 接住错误，不会让任何调用失败。VM 默认不记录这件事，要记录就得你开启：把 `Options.TrackRejections` 设成最多保留多少个 promise（最大 1024），脚本和它的任务运行完之后，用 `UnhandledRejections` 读出来。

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

每个原因都读成一个 `*Error`，文字最多保留 8 KiB。`dropped` 是放不下而没有记录的拒绝数。这个选项是 0 时什么都不记录。

## 停止之后 {#after-a-stop}

超时、取消或内存不足会丢掉还在队列里的任务和进行中的异步调用，它们本来要完成的 promise 会永远等待下去。见[超时和内存上限](timeouts-and-memory-limits.zh-CN.md#what-the-vm-is-good-for-afterwards)。
