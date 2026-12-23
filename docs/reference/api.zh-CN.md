---
summary: '按用途分组的 beastjs Go API 速查表：每个函数是做什么的、是哪个版本加入的，以及讲解它的指南'
description: '按任务查找 beastjs 的 Go 函数：创建 VM、值、调用 Go、停下调用、错误、内存和 GC、时间和语言环境，以及 tifa 包。'
audience: app
order: 1
translatedFrom: 1596fe58abfd
read_when:
  - 想找能完成某件事的 Go 函数或类型，比如停下调用、读错误或回收内存
  - 给 Go API 加函数或类型（加在这里，写上版本）
  - 想知道某个函数是哪个版本加入的
  - 想知道 VM 在停下之后或内存耗尽之后还能做什么
---

# beastjs Go API 参考 {#beastjs-go-api-reference}

每个函数和类型的文档在 [pkg.go.dev](https://pkg.go.dev/github.com/liustack/beastjs)。本页是一张地图：每一项是做什么的、它是哪个版本加入的，以及讲解它的指南。刚接触这个模块？先读[在 Go 里运行 JavaScript](../start/run-javascript-in-go.zh-CN.md)。

v0.31.12 及之前的版本是以 `github.com/liustack/slowjs` 发布的（v0.30.0 到 v0.30.7 是 `github.com/liustack/quickjs`），v0.32.0 是 `github.com/liustack/tifajs`。v0.36.0 是让 API 变成现在这个样子的版本，所以多数条目写的是它。

## 建一个 VM {#making-a-vm}

- **`NewVM(*Options)`**（v0.36.0）：创建 VM。每个设置都是 `Options` 的一个字段：`MemoryLimit`、`Timeout`、`StackDepth`、`TimeZone`、`Clock`、`Strip` 和 `TrackRejections`。`*Options` 为 nil 和字段为零值都是默认值，不合理的设置会得到一个说明该给什么的错误。见[超时和内存上限](../guides/timeouts-and-memory-limits.zh-CN.md)。
- **`VM.Close()`**：释放 VM 和它持有的一切。关两次什么也不会发生。
- **`DefaultMemoryLimit`、`DefaultTimeout`、`NoLimit`**（v0.33.8）：128 MiB，10 秒，以及去掉上限用的值。
- **`VM.SetTimeout(d)`**（v0.36.0）：修改之后几次调用的超时。**`VM.SetGCThreshold(n)`**：修改下一次回收的阈值。**`VM.SetClock(now)`**（v0.28.2）：修改时钟。
- **`VM.OnClose(f)`**（v0.27.0）：VM 关闭时运行 `f`，这样自己保存着一张 VM 表的包可以删掉对应的条目。

## 值、脚本和模块 {#values-scripts-and-modules}

指南：[在 Go 里运行 JavaScript](../start/run-javascript-in-go.zh-CN.md)、[在 Go 和 JavaScript 之间传值](../guides/passing-values.zh-CN.md)、[在 Go 里运行 npm 包](../guides/npm-packages-and-modules.zh-CN.md)。

- **`VM.Eval(ctx, js)`、`VM.EvalValue(ctx, js)`、`VM.EvalFileValue(ctx, name, js)`**（v0.36.0）：运行脚本。`Eval` 返回 Go 值，`EvalValue` 返回要你释放的 `Value`，`EvalFileValue` 用一个文件名运行脚本。
- **`VM.EvalModule(ctx, name, js)`**（v0.36.0）：把 ES 模块运行到结束，顶层 `await` 也算在内。之后的模块可以用 `name` 导入它。
- **`VM.Call(ctx, function, args...)`、`VM.CallValue`**：调用一个用源码形式给出的函数，比如 `"parseInt"` 或 `"obj.method"`。
- **`VM.Compile(ctx, name, js)`、`VM.CompileModule`、`VM.EvalBytecode(ctx, b)`**（v0.36.0）：编译一次，在很多 VM 里运行。见[同时用很多个 VM](../guides/many-vms-and-pools.zh-CN.md)。
- **`VM.RunUntilIdle(ctx)`**（v0.36.0）：运行排队的 promise 任务，并等待异步的 Go 函数。**`VM.Await(ctx, v)`**：等一个 promise。见 [Promise 和 async/await](../guides/promises-and-async.zh-CN.md)。
- **`Value`**（所有权规则：v0.36.0）：对 JavaScript 值的引用。有 `Free`、`Dup`、`Get`、`GetValue`、`Set`、`Call`、`CallValue`、`Any`、`MarshalJSON`、`IsUndefined` 和 `VM`。只有方法返回给你的值才归你释放。`VM.NewObject`、`NewArray`、`NewString`、`NewStringLatin1`、`NewStringUTF16`、`NewInt`、`NewFloat64` 和 `GlobalObject` 用来创建值。
- **`Object`、`Undefined`、`Unsupported`**：对象或数组、`undefined`，以及没有 Go 形式的值（比如 symbol）在 Go 里的样子。数字一律是 `float64`（v0.36.0）。

## 停下一次调用 {#stopping-a-call}

指南：[超时和内存上限](../guides/timeouts-and-memory-limits.zh-CN.md)。

- **每个执行脚本或调用函数的方法，第一个参数都是 `context.Context`**（v0.36.0）。调用在 `ctx` 的截止时间和 eval 超时中较早的那个到来时结束，或者在 `ctx` 被取消时结束。运行 JavaScript 却不带 `ctx` 的方法（`Value.Get`、`Value.GetValue`、`Value.Set`、`Value.Any`、`Value.MarshalJSON`、`ErrorFromValue`、`UnhandledRejections`）只会在 eval 超时到来时停下。`Interrupt` 已删除：改为取消 `ctx`。
- **eval 超时对每个最外层调用计时**（v0.36.0）。Go 函数回头调用 VM 的调用，共用剩下的时间。`Await` 等 Go 函数的时间不计，`ctx` 的截止时间则把所有时间都算进去。

## 从 JavaScript 调用 Go {#calling-go-from-javascript}

指南：[在 JavaScript 里调用 Go 函数](../guides/calling-go-from-javascript.zh-CN.md)、[Promise 和 async/await](../guides/promises-and-async.zh-CN.md)。

- **`VM.SetGlobal(name, v)`**（v0.36.0）：把 Go 函数或值放到全局对象上。`v` 可以是 `*Builtin`、`func(Args) (Value, error)`、`Async(f)`、其他任何 Go 函数（参数和结果按类型转换）、一个 `Value`，或者其他任何 Go 值。
- **`NewBuiltin(name, length, fn)`**（v0.26.17）和 **`Args`**：什么都不转换的 Go 函数，开销和调用一个 JavaScript 函数差不多。`Args` 有 `Len`、`Number`、`String`、`WTF8`、`StringLen`（v0.30.3）、`Latin1`、`UTF16`、`Bool`、`Value`、`This` 和 `VM`。
- **`Async(f)`**（v0.36.0，原名 `RegisterAsyncFunc`，v0.33.9）：会等待的 Go 函数，在自己的 goroutine 上运行，脚本拿到一个 promise。**`ErrNeverSettles`**（v0.33.10）：没有任何东西能让它完成的 `Await` 或顶层 `await` 的错误。
- **`AsyncContextBuiltins()`**（v0.36.0）：两个函数，读取和设置 promise 任务携带的异步上下文，给 `AsyncLocalStorage` 用。
- **长字符串和结果**（v0.30.3）：`Args.String`、`Args.WTF8`、`NewString` 系列函数和结果的转换，会在这次调用的 `ctx` 结束、eval 超时或不可捕获的错误出现时停下。

## 错误 {#errors}

指南：[错误和调用栈](../guides/errors-and-stack-traces.zh-CN.md)、[超时和内存上限](../guides/timeouts-and-memory-limits.zh-CN.md#tell-what-ended-the-call)。

- **`*Error`、`ErrorFromValue(v)`**：读到 Go 里的异常，有 `Name`、`Message`、`Stack`，语法错误还有 `FileName`、`LineNumber` 和 `ColumnNumber`。在 Go 里创建的 `*Error` 的 `Error()` 是 `Name: Message`（v0.26.17）。
- **用 `errors.Is` 对 `ErrOutOfMemory`、`ErrInterrupted`、`ErrBroken` 和 `ErrClosed` 判断**（v0.36.0）：调用为什么结束，任何脚本都伪造不了。`ErrInterrupted` 是停下：eval 超时，这时也能匹配 `context.DeadlineExceeded`，或者 `ctx` 结束，这时也能匹配 `ctx.Err()`。`ErrBroken` 是只能用来 `Close` 的 VM。`ErrClosed` 是已经关掉的 VM，每个会返回 error 的方法都返回它，以前这里会 panic。`Close` 之后 `MemorySize`、`MemoryFree` 和 `GCThreshold` 返回 0。
- **`Options.TrackRejections` 和 `VM.UnhandledRejections()`**（v0.31.1，改成选项：v0.36.0）：留下没有处理函数就被拒绝的 promise，最多 `TrackRejections` 个，在脚本和它的任务跑完之后取出来，每个原因都读成 `*Error`，其中的文本截到 8 KiB。不开启的话，VM 一个也不留。
- **两个 goroutine 同时用一个 VM**（v0.33.8）：另一个 goroutine 正在 VM 里跑调用时，新开始的调用会 panic，panic 的话说明原因。它在改动任何东西之前就 panic，正在跑的调用照常继续。JavaScript 调用的 Go 函数仍然可以在自己的 goroutine 上再调用这个 VM，池也可以在两次调用之间把 VM 交给另一个 goroutine。JavaScript 在等一个 Go 函数返回时，另一个 goroutine 的调用和这个函数自己的调用分不出来，不一定能发现：这时会发生什么没有定义。
- **在 windows/arm64 机器上，发生故障时 CPU 的状态可能放不进 goroutine 栈下方的空间，这时调用 `NewVM`**（v0.31.12）：返回一个错误，写明 windows 打开了哪种扩展状态，并且不创建 VM。扩展状态是 SME、向量长于 256 位的 SVE，或者 windows 没有说明时，都属于这种情况。

### 停下之后 VM 还能做什么 {#what-a-vm-is-good-for-after-a-stop}

被停下或内存耗尽而结束的调用，会让 VM 处于两种状态之一。tifa 在任何一次渲染失败后都会关掉 VM，所以在 tifa 里这两种状态都无关紧要。（v0.31.7，停下清掉什么：v0.36.0。）

- **停下（`ErrInterrupted`）或者内存耗尽（`ErrOutOfMemory`）之后**，只要 `errors.Is(err, ErrBroken)` 为 false，每个方法都能用：读取值、`MemoryUsage`、`GC`、继续调用，以及 `Close`，它会释放 VM 持有的一切。被停下的最外层调用不会把它的异步工作留给下一次调用：队列里还没跑的任务都被丢掉，包括 `FinalizationRegistry` 的回调，之前的调用留给 `RunUntilIdle` 的也一样。`Async` 函数还在进行的调用被丢掉，它们的 `ctx` 被取消。`AsyncContextBuiltins` 设的异步上下文回到这次调用开始时的那个，`TrackRejections` 在这次调用里记下的拒绝被忘掉。这些工作本该兑现或拒绝的 promise 会一直停在 pending，对其中一个调用 `Await`，等到没有任务、也没有别的调用在进行时，返回 `ErrNeverSettles`。
- **JavaScript 自己留下的状态不变**，和 V8 里 `TerminateExecution` 之后一样。被跳过的 `finally` 永远不会再跑，所以它本该恢复的计数或变量保持停下时的值。写了一半的缓存保持写了一半：第一次用到时才准备所需数据的库，比如 Highlight.js 编译一种语言，之后每次调用都可能失败。在 pending 时存进变量的 promise（`cache ??= load()`）永远停在 pending。求值途中被停下的模块被记成失败，之后每次 `import` 它都会被拒绝。初始化被停下的全局 `let` 一直处于未初始化状态。停下之后继续留着 VM 的程序，要预料到脚本会出这类错误：最稳妥的做法是出第一个这类错误时就关掉 VM。
- **VM 被杀掉之后**（`errors.Is(err, ErrBroken)`，被杀掉的那次调用还能匹配 `ErrInterrupted`），它只能用来 `Close`。`MemorySize`、`MemoryFree` 和 `GCThreshold` 仍然能用，会返回 error 的方法（包括 `GC`、`ReleaseMemory` 和 `SetGCThreshold`）返回一个能匹配 `ErrBroken` 的错误，其余的方法（包括 `MemoryUsage`）会 panic。

返回了值的调用不会在 VM 里留下还没处理的异常，哪怕之前停过。

## 内存和 GC {#memory-and-gc}

指南：[同时用很多个 VM](../guides/many-vms-and-pools.zh-CN.md)。

- **`VM.GC(ctx, kind)`**（v0.36.0）：现在就回收，`FullGC` 或 `YoungGC`（v0.27.3），然后运行这次回收排队的 `FinalizationRegistry` 回调，以及它们排队的任务。`YoungGC` 只回收上次回收之后新做出来的东西，所以代价大约是一次渲染产生的垃圾。`ExampleVM_GC` 展示了 tifa 的池怎么做。
- **`VM.MemorySize()` 和 `VM.GCThreshold()`**（v0.26.17，改成 `int64`：v0.36.0）：VM 占用的内存，以及它下一次回收的阈值。API 里每个字节数都是 `int64`。
- **`VM.MemoryFree()`**（v0.31.4）：`MemorySize` 里没有任何在用的块占着的部分。完整的 `GC` 之后，`MemorySize() - MemoryFree()` 是存活对象占的内存，池可以用它来判断一个越长越大的 VM。
- **`VM.MemoryUsage()` 和 `VM.ReleaseMemory()`**（v0.26.17）：看 VM 持有什么，并把它留着没用的内存还给系统。
- **`SharedBytecode`、`NewSharedBytecode(bytecode)`**（v0.28.1，统一成 `EvalBytecode`：v0.36.0）：很多 VM 从同一份拷贝加载的字节码，源码文本和行号表在整个进程里只保存一份。有 `Bytes`、`Len` 和 `Close`。
- **保留的 shape**（v0.26.16）：VM 最多保留 2048 个普通对象的 shape，也就是引擎记录一个对象有哪些键的结构，留给下一个键相同的对象用。现在不再是设置项。

## 源码和时间 {#source-and-time}

指南：[错误和调用栈](../guides/errors-and-stack-traces.zh-CN.md#name-your-scripts)、[内置了什么、没有什么](built-in.zh-CN.md)。

- **`Options.Strip`**，`StripSource` 和 `StripDebug`（v0.26.17）：编译出的函数不带源码（`toString` 显示 `[native code]`），或者不带行号和列号。
- **`VM.EvalFileValue`**（v0.31.0）：脚本在调用栈和语法错误里的名字。注释 **`//# sourceURL=NAME`**（v0.33.9）给从字符串编译出的代码起名字。
- **`Options.Clock`、`VM.SetClock(now)` 和 `VM.Now()`**（v0.28.2）：VM 的挂钟，`Date`、`Intl` 和 `Temporal` 都读它。nil 是 `time.Now`。
- **`Options.TimeZone`**（v0.34.0，改成选项：v0.36.0）：`Intl` 和 `Temporal.Now` 的默认时区，默认是 UTC。不认识的名字会让 `NewVM` 返回错误。
- **`Temporal`**（v0.27.0）、**`URL` 和 `URLSearchParams`**（v0.30.3）以及 **`Intl`**：从 v0.34.0 起每个 VM 都内置，每个在脚本第一次用到时才创建。`intl`、`temporal` 和 `url` 这几个包已经删除（v0.35.0）。
- **`TextEncoder` 和 `TextDecoder`**（v0.36.3）：每个 VM 都内置，支持 UTF-8，在脚本第一次用到其中一个时才创建。`TextDecoder` 还能读 windows-1252（v0.36.6）。
- **构建标签 `beastjs_nointl`**（v0.34.0）：把 `Intl` 和 `Temporal` 的代码和数据从二进制里去掉。这时 `Options` 里写 `TimeZone` 是错误，`toLocaleString`、`toLocaleDateString`、`toLocaleTimeString`、`localeCompare`、`toLocaleUpperCase` 和 `toLocaleLowerCase` 收到语言环境或选项时抛 `TypeError`，消息里写着这个标签（v0.33.8）。

## 让 React 渲染更快 {#rendering-react-faster}

指南：[在 Go 里把 React 渲染成 HTML](../guides/render-react.zh-CN.md)。

包 `github.com/liustack/beastjs/tifa`（v0.31.1）只为 tifa 服务：它的名字和作用跟着 tifa 构建的打包文件走。`tifa.Register(vm)` 在 VM 上定义名字是 `__tifa_*` 的函数，`tifa.RegisterHook(vm, name)` 只定义其中一个，`tifa.Hooks()` 列出这些名字。每个函数都用 C 写在引擎里，替 React 或 emotion 里一个热点函数干活：

- **`__tifa_escape`**（v0.29.2）：像 React DOM 那样把文本转义成 HTML。
- **`__tifa_copy_props`**（v0.29.3）：`createElement` 和 `cloneElement` 里复制 props 的循环。
- **`__tifa_start_tag` 和 `__tifa_end_tag`**（v0.29.10）：React DOM 服务端渲染器写出的元素开始标签和结束标签。
- **`__tifa_murmur2__`**（v0.31.2）：`@emotion/hash` 的哈希。
- **`__tifa_random_bytes__` 和 `__tifa_async_context__`**：来自 Go 的随机字节，以及异步上下文对象。

包 `github.com/liustack/beastjs/fmt` 给 VM 提供 Go 的 `fmt.printf`、`fmt.println`、`fmt.sprint` 和 `fmt.sprintf`。见[内置了什么、没有什么](built-in.zh-CN.md#the-fmt-package)。

## 不写 Go {#without-go}

- **`beastjs` 命令**（v0.31.0）：在这个引擎里运行一个 JavaScript 文件，设置和 tifa 一样，带 `print`、`console.log`，超时和内存上限都生效。见[用 beastjs 命令运行 JavaScript 文件](../start/command.zh-CN.md)。
