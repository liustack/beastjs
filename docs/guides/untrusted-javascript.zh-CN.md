---
summary: '怎样用 beastjs 在 Go 程序里运行不可信的 JavaScript：脚本能碰到什么（只有你给它的），超时、内存、栈和字符串的上限，你交出去的 Go 函数里仍然归你负责的事，以及怎样把用户彼此隔开'
description: '用 beastjs 在 Go 里安全运行不可信的 JavaScript：没有文件、网络和进程，上限一定生效，以及怎样交出 Go 函数。'
audience: app
order: 8
translatedFrom: 4607ce5b4559
read_when:
  - 要运行用户、客户或插件写的脚本，比如规则、模板或公式
  - 想知道脚本在 beastjs 的 VM 里能碰到什么，能不能读文件或建立网络连接
  - 脚本里有死循环、永远不会结束的正则表达式，或者内存炸弹
  - 想决定怎样把一个用户的脚本和另一个用户的隔开
---

# 在 Go 里安全地运行不可信的 JavaScript {#run-untrusted-javascript-safely-in-go}

让用户用 JavaScript 写规则、模板或公式，在多数运行时里提供起来容易，做安全却很难。beastjs 的 VM 从一间封闭的房间开始：**脚本只能用引擎内置的东西，和你通过 Go API 交给它的东西。** 这里没有文件系统，没有网络，没有定时器，没有进程，也没有 `require`，所以它们都不需要被关掉。

## 脚本能碰到什么 {#what-a-script-can-reach}

下面的例子在一个超时 300 ms、内存上限 32 MiB 的 VM 里运行九个脚本，其中有些是恶意的：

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

- **VM 之外什么都碰不到。** `require`、`process`、`fetch`、`setTimeout` 和 `WebAssembly` 都不存在。脚本读不到你的 Go 程序的内存，一个 VM 也看不到另一个 VM。
- **时间和内存会结束调用**，不管脚本怎么写：死循环、永远回溯的正则表达式和不停分配的循环，都会在上限处停下，之后脚本里的 `catch` 或 `finally` 都不会运行。见[超时和内存上限](timeouts-and-memory-limits.zh-CN.md)。
- **失控的递归**会在固定的深度抛出 `RangeError`（`Options.StackDepth`，默认 5000）。
- **太大的字符串或数组**会抛出 `RangeError`，或者以内存不足结束。
- **不能阻塞线程。** `Atomics.wait` 会抛出错误，而不是等待。
- **`eval` 和 `new Function` 是有的。** 它们在同一个 VM 里运行 JavaScript，受同样的上限约束，不会给脚本更多东西。

脚本能做的事是：在上限之内用掉时间和内存，读你放在全局对象上的东西，调用你交给它的 Go 函数。这三件事要提前考虑好。

## 要设置的上限 {#limits-to-set}

默认的 10 秒和 128 MiB 适合服务器渲染。给用户脚本，要在 `Options` 里设得更低：

```go
vm, err := beastjs.NewVM(&beastjs.Options{
	Timeout:     200 * time.Millisecond,
	MemoryLimit: 16 << 20,
	StackDepth:  500,
})
```

调用时也给一个 `context`，截止时间用它服务的那个请求的截止时间：调用在两者中较早的那个到来时结束。任何一次停止之后，都关掉 VM，再做一个新的（见[停止之后 VM 还能做什么](timeouts-and-memory-limits.zh-CN.md#what-the-vm-is-good-for-afterwards)）。

内存上限数的是 VM 持有的内存。你自己的 Go 函数分配的内存，要你自己约束。

## 你交出去的 Go 函数 {#the-go-functions-you-hand-over}

你交给脚本的每个函数，都是通向 VM 之外的一扇门，脚本可以用任何参数、想调多少次就调多少次，直到超时。把它的参数当作来自互联网的输入：

- **检查参数。** 普通 Go 函数（见[在 JavaScript 里调用 Go 函数](calling-go-from-javascript.zh-CN.md)）只有在参数能转成它的形参类型时才会被调用，调用错了会在脚本里抛出 `TypeError`。用 `func(Args) (Value, error)` 做的函数什么都不转换：对每个 `Number`、`String` 和 `Bool` 都要检查 `ok`。
- **限制大小。** `Args.StringLen(i)` 不复制字符串就读出长度，所以函数可以先拒绝过长的字符串，就像上面的 `emit`。你返回的内容也要限制大小。
- **给得越少越好。** 按键读一条记录的函数，比执行查询的函数更安全。为某一个租户做的函数，应该在闭包里持有这个租户的数据，而不是根据参数去查。
- **留意时间。** 阻塞的 Go 函数不会被超时打断。需要等待的东西用 `beastjs.Async` 来做，并给它一个截止时间（见 [Promise 和 async/await](promises-and-async.zh-CN.md)）。
- **Go 函数里的 panic** 会一直传到你的 Go 代码，脚本看不到它。在你调用 `Eval` 的地方 `recover` 它。

你放在全局对象上的值，脚本都能读到。不要把密钥放在那里。

## 把用户隔开 {#keep-users-apart}

VM 会保留脚本留下的东西：全局变量，甚至对 `Object.prototype` 的修改。所以：

- 每个用户、每个租户或每个不可信的脚本都用自己的 VM，永远不要在一个 VM 里运行两方的代码。
- 同一方复用 VM 时，要确保它的脚本不依赖一次停止可能留下的做了一半的状态。
- 永远不要加载用户给的字节码。字节码加载时不做检查：只对你自己的源码用 `Compile`（见[同时用很多个 VM](many-vms-and-pools.zh-CN.md#compile-once-share-the-bytecode)）。

## 多一层防护 {#defence-in-depth}

引擎保证上限一定生效，脚本碰不到你没交给它的东西。Go 进程本身也要只给它需要的最少权限，比如不用特权用户、放进容器，或者用系统给它设内存上限，这样你自己的 Go 函数里有错误、或者任何一层出了故障，代价都很小。如果发现脚本逃出了它的 VM、越过了上限或让进程崩溃，请按[安全政策](https://github.com/liustack/beastjs/security/policy)报告。
