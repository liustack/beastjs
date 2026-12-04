---
summary: 'Go API 在 NewVM、Eval、Call 和 Value 之外还有什么：每个函数和类型、它的用途、在 tifa 里带来的收益，以及它是哪个版本加入的'
audience: user
order: 2
read_when:
  - 想找 Eval 和 Call 之外的 Go 函数
  - 给 Go API 加函数或类型（加在这里）
  - 想知道某个函数是哪个版本加入的
  - 不写 Go 就运行引擎（beastjs 命令）
translatedFrom: fc77505001e8
---

# Eval 和 Call 之外的 Go API

[English](api.md) · 简体中文

API 的文档在 [pkg.go.dev](https://pkg.go.dev/github.com/liustack/beastjs)。每个程序都从 `NewVM`、`VM.Eval`、`VM.Call` 和 `Value` 开始。除此之外，还有下面这些函数。每一项都链接到一篇文档，说明它为什么安全、是怎么测量的。v0.31.12 及之前的版本是以 `github.com/liustack/slowjs` 发布的（v0.30.0 到 v0.30.7 是以 `github.com/liustack/quickjs` 发布的），v0.32.0 是以 `github.com/liustack/tifajs` 发布的。

## 建一个 VM

- **`NewVM(*Options)`**（v0.36.0）：VM 的每一项设置都是 `Options` 的一个字段，在建 VM 时给出：`MemoryLimit`（字节数，默认 128 MiB，`NoLimit` 为不限）、`Timeout`（每次最外层调用的时限，默认 10 秒，`NoLimit` 为不限）、`StackDepth`（默认 5000，最大 10000）、`TimeZone`（默认 UTC）、`Clock`（默认 `time.Now`）、`Strip` 和 `TrackRejections`。`*Options` 为 nil 和字段为零值都是默认。没有意义的设置，比如低于 128 KiB 的内存上限、超过 10000 的栈深、不是 `NoLimit` 的负数时限，会让 `NewVM` 返回一个说明该怎么给的错误。被它取代的 setter 对这样的值一声不吭地照收：低于 128 KiB 的上限按 128 KiB 算，超过 10000 的栈深按 10000 算。比 128 KiB 高不了多少的上限建得成，但第一次调用就会失败，因为新建的 VM 本身约占 280 KiB。`SetMemoryLimit`、`SetMaxStackSize`、`SetTimeZone`、`SetStrip`、`TrackRejections`、`SetShapeCache` 和 `SetRegExpCache` 都删掉了，`SetEvalTimeout` 改名为 `SetTimeout`，它只收大于 0 的时长或 `NoLimit`，传 0 会返回错误：`SetEvalTimeout` 把 0 当作不设时限，`Options.Timeout` 把 0 当作默认值。按剩余的预算设时限时，先确认它大于 0。`DefaultEvalTimeout` 改名为 `DefaultTimeout`。shape 缓存和正则缓存的大小不再是设置：没有程序改过它们，每个 VM 都留 2048 个 shape 和 512 个正则。`SetTimeout`、`SetClock` 和 `SetGCThreshold` 保留，因为程序会在两次调用之间设它们，比如把时限设成一次渲染剩下的时间。需要给某个 VM 另一个上限的程序，另建一个 VM。[vm.go](../../vm.go)

## 值、脚本和模块

- **`Value` 归谁，只有一条规则**（v0.36.0）：方法返回给你的 `Value` 归你，用完 `Free` 一次。你传给方法的 `Value`，以及 JavaScript 调用你的 Go 函数时交给它的 `Value`，都是借用：还归给出它的一方，要留到调用之后，就留它的 `Dup`。你的 Go 函数返回的交给 JavaScript。返回 error 的方法不返回 `Value`，`Close` 会释放这个 VM 剩下的所有 `Value`，所以留到 VM 关闭的 `Value` 不用 `Free`，`Close` 之后也不再用任何 `Value`。成对的方法，`Eval` 和 `EvalValue`、`Call` 和 `CallValue`、`Value.Call` 和 `Value.CallValue`、`Value.Get` 和 `Value.GetValue`，只差在这一点：名字以 `Value` 结尾的返回要释放的 `Value`，另一个返回 Go 值。不合这条规则的方法都删掉了：`EvalThis` 和 `EvalThisValue` 会接管传给它们的 `Value`（改用 `Value.Set` 设属性），`Value.Then` 返回一个大多数人用不上的 promise，还有 `NewPromiseCapability` 和类型 `PromiseCapability`（从 Go 兑现或拒绝 promise 用 `Async` 函数）。`fmt.Register` 改为借用传给它的对象，原来会释放它：传全局对象本身，不传它的 `Dup`。[value.go](../../value.go)
- **`Value.Get(name)`、`Value.GetValue(name)` 和 `Value.Set(name, v)`**（v0.36.0）：按名字读写属性，和 JavaScript 一样：getter、setter 和 proxy 都会运行，写失败是 `TypeError`，和严格模式一样。`Set` 转换 `v` 的方式和 `Call` 转换参数一样，放上去的 Go 函数以属性名为名字。它们取代了类型 `Atom`、`VM.NewAtom`，`VM` 和 `Value` 上的 `GetProperty`、`GetPropertyValue`、`SetProperty`、`SetPropertyValue`，以及 `Value.Property`。`NewObjectValue` 改名为 `NewObject`，`Value.VM` 的接收者是 `Value`，不再是指针。`UndefinedValue` 删掉了：零值 `Value{}` 就是 undefined。[value.go](../../value.go)
- **`VM.RunUntilIdle(ctx)`**（v0.36.0）：运行 VM 的任务，也就是 promise 的回调和 `await` 之后的部分，并应用它的 `Async` 函数返回的结果，等还在进行的调用，直到没有可跑的也没有可等的。抛错的任务不会让别的任务停下，第一个这样的异常就是返回的错误。没有谁会自己去跑这些任务：用 promise 的程序在发起工作的调用之后调它，池在每次渲染之后调它。停下会丢掉剩下的任务和还在进行的调用，和停下结束任何一次调用时一样。在 JavaScript 调用的 Go 函数里调它会返回错误，因为任务从不在脚本中途运行。它取代了 `ExecutePendingJobs`，那个方法只跑任务，不等 Go 函数，返回跑了几个任务。没有 `Async` 函数在进行时，两者做的事一样。[eval.go](../../eval.go)
- **`Eval(ctx, js)`、`EvalValue(ctx, js)` 和 `EvalFileValue(ctx, name, js)` 跑脚本，`VM.EvalModule(ctx, name, js)` 跑模块**（v0.36.0）：参数 `flags` 和常量 `EvalGlobal`、`EvalModule` 都删掉了。`EvalModule` 把模块跑到结束，顶层 `await` 和它等的 `Async` 函数都算在内，返回模块抛出的错误或它没有接住的拒绝。之后的模块按 `name` 导入它。顶层 `await` 再也没有东西能兑现时返回错误，`ErrNeverSettles` 能匹配它，原来用 `EvalModule` 调 `Eval` 返回一个要调用方自己兑现的 promise。eval 超时不计等 `Async` 函数的时间，`ctx` 的截止时间计：`ctx` 既没有截止时间也不会被取消时，一个永远不返回的 Go 函数会让 `EvalModule` 一直等下去。[eval.go](../../eval.go)
- **`VM.Compile(ctx, name, js)` 和 `VM.CompileModule(ctx, name, js)` 返回 `*SharedBytecode`，用 `VM.EvalBytecode(ctx, b)` 运行**（v0.36.0）：原来载入字节码有四个方法，`[]byte` 的 `EvalBytecode` 和 `EvalBytecodeValue`，以及 `EvalSharedBytecode` 和 `EvalSharedBytecodeValue`，现在只有一个。模块像 `EvalModule` 那样跑到结束。`SharedBytecode.Bytes()` 把字节码复制出来，给要存盘的程序用，`NewSharedBytecode` 再把它载入。从没 `Close` 的 `SharedBytecode`，在 Go 回收它、载入过它的 VM 都关掉之后释放。[sharedbytecode.go](../../sharedbytecode.go)


## 停下一次调用

- **每个执行脚本或调用函数的方法，第一个参数都是 `context.Context`**（v0.36.0）：`Eval` 和它的各个变体、`EvalModule`、`EvalBytecode`、`Compile`、`CompileModule`、`Call`、`CallValue`、`Value.Call`、`Value.CallValue`、`RunUntilIdle`、`Await` 和 `GC`。`Value.Get`、`Value.GetValue`、`Value.Set`、`Value.Any`、`Value.MarshalJSON`、`ErrorFromValue` 和 `UnhandledRejections` 不带 `ctx`：它们运行的 getter、setter、proxy trap 或 `toJSON` 只在 eval 超时时停下。调用在 `ctx` 的截止时间和 eval 超时两者中较早的那个停下，`ctx` 被取消时也停下。已经结束的 `ctx` 在任何 JavaScript 运行之前就返回它的错误，这同样算一次停下。这种停下和 eval 超时一样：`catch` 看不到它，还在队列里的任务被丢掉（见[错误](#错误)），VM 接着接受下一次调用。调用返回之后才结束的 `ctx` 什么也不会停下。停下的错误能匹配 `ctx.Err()`，匹配不了传给 `context.WithCancelCause` 的原因：要读原因，用 `context.Cause(ctx)`。`context.Background()` 没有开销，能取消的 `ctx` 也不让调用自己多分配内存：引擎在读 eval 超时的地方顺带读它的 done 通道。新建的 `context.WithCancel` 在第一次 `Done` 时才建这个通道，这是 context 包里的一次分配，任何监听取消的做法都免不掉。`Interrupt` 去掉了：改为取消这次调用的 `ctx`。[entry.go](../../entry.go)
- **eval 超时按每次最外层调用计**（v0.36.0）：JavaScript 调用的 Go 函数里再发起的调用，和外面那次调用共用剩下的时间，`Await` 等另一个 goroutine 上的 Go 函数的时间不计在内。`ctx` 的截止时间计的是全部时间，等待也算。[vm.go](../../vm.go)

## 从 JavaScript 调用 Go

- **`VM.SetGlobal(name, v)`**（v0.36.0）：把 Go 函数或值放到全局对象上的唯一入口，属性可写、可配置、不可枚举，和内置对象一样。`v` 可以是 `*Builtin` 或 `func(Args) (Value, error)`，它们什么都不转换，可以是 `Async(f)`，可以是其他任何 Go 函数，参数按它的参数类型转换，结果再转换回去，最后一个结果是 error 时会被抛出，可以是 `Value`，`SetGlobal` 只是借用它，也可以是其他任何 Go 值，像 `Call` 的参数那样转换。全局对象上已有的名字会被替换，不能重新定义的属性会返回 error。`func(Args) (Value, error)` 属于它的 VM，不占进程里 Builtin 的位置，所以闭包里带着某个 VM 状态的函数就交给这里。`RegisterFunc`、`RegisterHostFunc`、`RegisterAsyncFunc`、`NewBuiltinFunction` 和类型 `HostFunc` 都删掉了：把函数交给 `SetGlobal`，`HostFunc` 改成 `func(args ...any) (any, error) { return fn(args) }`，要快就写成 `func(a Args) (Value, error)`，原来用 `RegisterFunc` 的 `wantThis` 的，改从 `Args.This` 读 `this`。`Call` 和 `Value.Call` 的参数也可以是 `*Builtin`、`func(Args) (Value, error)` 或 `Async(f)`。[setglobal.go](../../setglobal.go)
- **交给 `any` 的数一律是 `float64`**（v0.36.0）：`Eval`、`Call`、`Value.Any` 和类型为 `any` 的参数给出的每个数都是 `float64`，不管是不是整数，和 encoding/json 一样。原来引擎按整数存的整数给的是 `int`，所以 `32 / 2` 和 `0.5 * 32` 的类型不一样。Go 函数的参数按它自己的类型转换数，和 encoding/json 填字段一样：`func(n int)` 收 `16` 和 `0.5 * 32` 都行，`func(x float64)` 能收 `16`，`1.5` 或者超出这个类型范围的数会抛出一个 `TypeError`，里面写明是哪个参数。[setglobal.go](../../setglobal.go)
- **`NewBuiltin(name, length, fn)`**（v0.26.17，交给 `SetGlobal`：v0.36.0）：JavaScript 像调用 `Math.max` 那样调用的 Go 函数，不用反射。`fn` 从 `Args` 读参数（`Number`、`String`、`Bool`、`Value`、`This`、`VM`，以及 `Latin1` 或 `UTF16`，按引擎保存字符串的样子读它的字符），这些方法什么都不转换，`fn` 返回一个 `Value`。一次把两个数相加的调用，在 Apple M4 上约 30 ns，用 `SetGlobal` 的 `func(x, y int) int` 则约 165 ns，它靠反射转换参数。一个 Builtin 在每个进程里只创建一次：多个 goroutine 上的 VM 会同时调用它。它返回的 `*Error` 按 `Name` 指定的构造函数抛出（`Error`、`TypeError`、`RangeError`、`SyntaxError`、`ReferenceError` 或 `InternalError`），其他错误都作为 `TypeError` 抛出。[详情](../internals/changes/go-api.md#builtin-a-go-function-called-as-a-built-in)
- **对长字符串调用 `Args.String`、`Args.WTF8`、`VM.NewString`、`VM.NewStringLatin1` 和 `VM.NewStringUTF16`**（v0.30.3）时，遇到这次调用的 `ctx` 结束、eval 超时或这次调用的不可捕获错误就会停下，和引擎里的循环一样：`String` 和 `WTF8` 返回的 ok 为 false，`NewString` 这几个函数返回那个错误，不返回字符串，这次调用以这个错误结束。`SetGlobal` 的 Go 函数的字符串参数和结果，以及元素很多的结果，也是这样。[详情](../internals/changes/go-api.md#long-strings-and-results-stop-converting-at-the-limits-of-the-call)
- **`Args.StringLen(i)`**（v0.30.3）：字符串参数的长度，按 JavaScript 的算法以 UTF-16 码元计，读的时候既不转换也不拼接字符串，所以 Builtin 可以在读任何内容之前，就拒绝对它来说太长的字符串。不管字符串多长，它花的时间都一样，也不分配内存。[详情](../internals/changes/go-api.md#argsstringlen-reads-the-length-of-a-string-in-place)
- **`VM.NewArray(vals...)`**（v0.26.17）：用 Go 里的值创建一个数组，创建方式和数组字面量一样，所以页面放在 `Array.prototype` 上的 setter 永远不会运行。[详情](../internals/changes/go-api.md#newarray)
- **`AsyncContextBuiltins()`**（v0.28.5 时是变量 `GetAsyncContext` 和 `SetAsyncContext`，改成函数：v0.36.0）：两个 Builtin，读取和设置 promise 任务随身带着的一个对象。`then` 或 `await` 运行时，带的是它注册时设置的那个对象，所以基于它们写的 `AsyncLocalStorage` 在 `await` 之后也能找到自己的 store，和 Node 一样。从不设置这个对象的 VM，运行 promise 和以前一样。[详情](../internals/changes/go-api.md#the-async-context-of-promise-jobs)
- **`Async(f)` 和 `VM.Await(ctx, v)`**（v0.33.9 时是 `VM.RegisterAsyncFunc(name, f)`，`Async`：v0.36.0）：会阻塞的 Go 函数，比如向服务器发一个请求，在自己的 goroutine 上运行，JavaScript 拿到一个 promise。用 `VM.SetGlobal(name, Async(f))` 定义它，`f` 的形式是 `func(ctx context.Context, args...) (R, error)`，`f` 返回时、VM 关闭时，以及一次停下结束对 VM 的调用时，`ctx` 都会被取消，停下会丢掉还在进行的调用。`Await` 在使用 VM 的那个 goroutine 上运行 VM 的任务，兑现或拒绝这些 promise，直到传给它的 promise 有了结果，然后返回它的值：这时可能还剩别的任务和调用，留给 `RunUntilIdle`。VM 没有事件循环，也没有自己的 goroutine：两次调用之间什么都不运行，JavaScript 只能碰到 `f` 碰到的东西。eval 超时只计 JavaScript 在 `Await` 里运行的时间，不计等待的时间。`Await` 的 `ctx` 两者都限制：它结束时，JavaScript 在下一次轮询时停下，等待立刻结束。`f` 返回的错误会让 promise 被拒绝，`f` 的 panic 会从 `Await` 继续抛出，一个 VM 同时最多运行 1,024 个这样的调用。`f` 拿到的 `ctx` 从 `context.Background()` 派生，不是从发起它的那次调用的 `ctx` 派生，所以那个 `ctx` 里的值到不了 `f`：`f` 需要的东西作为参数传进去。[async.go](../../async.go)
- **`ErrNeverSettles`**（v0.33.10）：用 `errors.Is(err, beastjs.ErrNeverSettles)` 能认出 `Await` 的这种错误：promise 永远不会有结果，因为没有待办的任务，也没有进行中的异步 Go 函数调用。它和 promise 被拒绝或停下的错误都区分得开。[async.go](../../async.go)

## 错误

- **用 `errors.Is` 对 `ErrOutOfMemory`、`ErrInterrupted`、`ErrBroken` 和 `ErrClosed` 判断**（v0.36.0）：调用为什么结束，任何脚本都伪造不了。`ErrInterrupted` 是停下：eval 超时，这时也能匹配 `context.DeadlineExceeded`，或者这次调用的 `ctx` 结束，这时也能匹配 `ctx.Err()`。`ErrBroken` 是只能用来 `Close` 的 VM：被杀掉、引擎出了故障，或者有 Go 的 panic 穿过了引擎。关掉这样的 VM，再建一个新的。`ErrClosed` 是已经关掉的 VM。关掉或坏掉的 VM，每个会返回 error 的方法都返回这两个错误，以前这里会 panic，`Close` 之后 `MemorySize`、`MemoryFree` 和 `GCThreshold` 返回 0。它们取代了 `*Error` 的字段 `Uncatchable`、`OutOfMemory` 和 `Interrupted`（v0.26.7）以及 `ErrKilled`，`ErrKilled` 匹配的情况现在由 `ErrBroken` 匹配。[errors.go](../../errors.go)
- **停下之后 VM 还能做什么**（v0.31.7，停下清掉什么：v0.36.0）：被停下或内存耗尽而结束的调用，会让 VM 处于两种状态之一。tifa 在任何一次渲染失败后都会关掉 VM，所以在 tifa 里这两种状态都无关紧要。
  - 停下（`ErrInterrupted`）或者内存耗尽（`ErrOutOfMemory`）之后，只要 `errors.Is(err, ErrBroken)` 为 false，每个方法都能用：读取值、`MemoryUsage`、`GC`、继续调用，以及 `Close`，它会释放 VM 持有的一切。被停下的最外层调用不会把它的异步工作留给下一次调用：队列里还没跑的任务都被丢掉，包括 `FinalizationRegistry` 的回调，之前的调用留给 `RunUntilIdle` 的也一样，`Async` 函数还在进行的调用被丢掉，它们的 `ctx` 被取消，`AsyncContextBuiltins` 设的异步上下文回到这次调用开始时的那个，`TrackRejections` 在这次调用里记下的拒绝被忘掉。这些工作本该兑现或拒绝的 promise 会一直停在 pending，对其中一个调用 `Await`，等到没有任务、也没有别的调用在进行时，返回 `ErrNeverSettles`。
  - 这样停下之后，JavaScript 自己留下的状态不变，和 V8 里 `TerminateExecution` 之后一样。被跳过的 `finally` 永远不会再跑，所以它本该恢复的计数或变量保持停下时的值。写了一半的缓存保持写了一半：第一次用到时才准备所需数据的库，比如 Highlight.js 编译一种语言，之后每次调用都可能失败。在 pending 时存进变量的 promise（`cache ??= load()`）永远停在 pending。求值途中被停下的模块被记成失败，之后每次 `import` 它都会被拒绝。初始化被停下的全局 `let` 一直处于未初始化状态。停下之后继续留着 VM 的程序，要预料到脚本会出这类错误：最稳妥的做法是出第一个这类错误时就关掉 VM。
  - VM 被杀掉之后（`errors.Is(err, ErrBroken)`，被杀掉的那次调用还能匹配 `ErrInterrupted`），它只能用来 `Close`。`MemorySize`、`MemoryFree` 和 `GCThreshold` 仍然能用，会返回 error 的方法（包括 `GC`、`ReleaseMemory` 和 `SetGCThreshold`）返回一个能匹配 `ErrBroken` 的错误，其余的方法（包括 `MemoryUsage`）会 panic。

  返回了值的调用不会在 VM 里留下还没处理的异常，哪怕之前停过。
- **两个 goroutine 同时用一个 VM**（v0.33.8）：每个读或改 VM 的方法都先占住 VM，所以另一个 goroutine 正在 VM 里跑调用时，新开始的调用会 panic，panic 的话说明原因。它在改动任何东西之前就 panic，正在跑的调用照常继续。JavaScript 调用的 Go 函数仍然可以在自己的 goroutine 上再调用这个 VM，池也可以在两次调用之间把 VM 交给另一个 goroutine。JavaScript 在等一个 Go 函数返回时，另一个 goroutine 的调用和这个函数自己的调用分不出来，不一定能发现：这时会发生什么没有定义，和这个版本之前一样。发现了的话，这个 VM 之后除了 Close 什么方法都不接受。这项检查每次调用花两次原子操作。[vm.go](../../vm.go)
- **不带 Intl 的构建收到语言环境**（v0.33.8）：用标签 `beastjs_nointl`（v0.34.0）构建时，`toLocaleString`、`toLocaleDateString`、`toLocaleTimeString`、`localeCompare`、`toLocaleUpperCase` 和 `toLocaleLowerCase` 收到语言环境或选项时抛 `TypeError`，消息里写着这个标签，引擎原本会忽略它们。两样都不给时，结果和以前一样。[vm.go](../../vm.go)
- **在 windows/arm64 机器上，发生故障时 CPU 的状态可能放不进 goroutine 栈下方的空间，这时调用 `NewVM`**（v0.31.12）：返回一个错误，写明 windows 打开了哪种扩展状态，windows 给出了大小时也写上大小，并且不创建 VM。这种情况是：扩展状态是 SME，或者是向量长于 256 位的 SVE，或者 windows 没有说明。在那里发生故障时，写入可能越过栈进到堆里。[详情](../internals/changes/c-engine.md#room-for-a-fault-on-windows)
- **在 Go 里创建的 `*Error` 的 `Error()`**（v0.26.17）是 `Name: Message`，和 `Error.prototype.toString` 写出来的一样，以前这里是空的。从 JavaScript 拿到的错误保留引擎给的文本。[详情](../internals/changes/go-api.md#error-of-an-error-made-in-go)
- **`Options.TrackRejections` 和 `VM.UnhandledRejections()`**（v0.31.1 时是 `VM.TrackRejections(max)`，改成选项：v0.36.0）：留下没有处理函数就被拒绝的 promise，最多 `TrackRejections` 个，在脚本和它的任务跑完之后取出来，每个拒绝原因都读成 `*Error`，其中的文本截到 8 KiB，用来报告没有处理函数接住的拒绝。不开启的话，VM 一个也不留。读取进行的时候，如果它运行的 JavaScript 调用 `UnhandledRejections`，它会返回一个错误给这段 JavaScript，并且什么也不改。[详情](../internals/changes/go-api.md#trackrejections-and-unhandledrejections)

## 内存和 GC

- **`DefaultMemoryLimit` 和 `DefaultTimeout`**（v0.33.8，`DefaultTimeout` 原名 `DefaultEvalTimeout`）：新建的 VM 最多占 128 MiB，每次调用最多跑 10 秒，所以程序什么都不设，无休止分配内存或死循环的脚本也会停下并返回 `*Error`，不管脚本怎么 catch。`Options.MemoryLimit` 和 `Options.Timeout` 可以改这两个值，`SetTimeout` 改之后各次调用的时限，`NoLimit` 去掉其中一个。tifa 和 `beastjs` 命令都自己设。[vm.go](../../vm.go)
- **`VM.GC(ctx, kind)`**（v0.36.0）：马上回收，`FullGC` 或 `YoungGC`，然后在 `ctx` 和 eval 超时之下，运行这次回收排进队列的 `FinalizationRegistry` 回调，以及这些回调排进的任务，这样池在两次渲染之间就跑完它们，不留到下一次渲染开头。回收本身停不下来：eval 超时只计回调的时间，`ctx` 的截止时间两者都计。`ctx` 在回收途中结束时，返回一次停下的错误，这次回收排进队列的回调被丢掉。回调抛错时这个错误就是 `GC` 的返回值，VM 之后照常能用。回调运行时被停下，VM 和任何一次停下之后一样。返回的错误能匹配 `ErrBroken` 时，关掉这个 VM。在 JavaScript 调用的 Go 函数里调 `GC` 时只回收，任务和回调留到脚本结束后的下一次 `RunUntilIdle` 或 `GC`，因为 promise 任务从不在脚本中途运行。`ExampleVM_GC` 演示 tifa 的池什么时候回收、选 young 还是完整回收、设多大的 GC 阈值。它取代了 `RunGC`（v0.26.17）和 `RunYoungGC`（v0.27.3），那两个会把回调留在队列里，等下一次调用。[gc.go](../../gc.go)
- **`VM.MemorySize()` 和 `VM.GCThreshold()`**（v0.26.17，改用 `int64`：v0.36.0）：读取 VM 占用的内存和它下一次 GC 的阈值，这样程序可以在两次调用 JavaScript 之间回收内存，并为下一次调用设好阈值。API 里所有字节数都是 `int64`，「没有上限」只有 `NoLimit` 一种写法：`SetGCThreshold(NoLimit)` 让引擎不再自己回收，这时 `GCThreshold` 返回 `NoLimit`，其他负数传给 `SetGCThreshold` 会返回 error。[详情](../internals/changes/go-api.md#rungc-memorysize-and-gcthreshold)
- **`VM.MemoryUsage()` 和 `VM.ReleaseMemory()`**（v0.26.17，去掉 `keep` 和引擎自己的计数：v0.36.0）：查看 VM 持有什么，包括它的分配、从系统拿的内存（`Footprint`），以及它的对象、字符串、数组和函数，并把它留着的空闲内存还给系统，返回还了多少字节，这个数会把之前还过、现在仍空闲的部分再算一遍。引擎自己结构的计数，比如 atom、shape 和行号表，已经去掉，因为它们随引擎而变。[详情](../internals/changes/go-api.md#memoryusage-and-releasememory)
- **`VM.MemoryFree()`**（v0.31.4）：`MemorySize` 中没有被在用的块占着的那部分：一次回收清掉垃圾后，在存放留下对象的内存区（arena）里留下的空洞，以及 VM 留着复用的已释放块。完整的 `GC` 之后，`MemorySize() - MemoryFree()` 就是留下的对象占的内存，只要留下的还是同样的对象，它就不变，而 `MemorySize` 会随空洞上下波动，所以池可以用它判断一个 VM 是否在变大。[vm.go](../../vm.go)
- **young 回收，`GC(ctx, YoungGC)`**（v0.27.3）：只回收上次 GC 之后创建的对象，这样服务器每次渲染后跑一次 young GC，偶尔跑一次完整的 GC，每次 GC 花的时间大约只和一次渲染产生的垃圾相当。[详情](../internals/changes/young-collection.md)
- **`VM.OnClose(f)`**（v0.27.0）：VM 关闭时运行 `f`，这样在自己的表里按 VM 保存东西的包，可以在这时把它删掉。[详情](../internals/changes/go-api.md#onclose)
- **`NewSharedBytecode(bytecode)` 和 `VM.EvalBytecode(ctx, b)`**（v0.28.1 时是 `EvalSharedBytecode`，合成一个 `EvalBytecode`：v0.36.0）：载入同一份字节码的 VM，只保存一份其中函数的源码文本和行号表，所以 tifa 示例商店的每个 VM 少占 2.36 MiB，`toString` 和调用栈不变。[详情](../internals/changes/go-api.md#sharedbytecode)
- **留住的 shape**（v0.26.16 时是 `VM.SetShapeCache(n)` 和 `DefaultShapeCache`，现已删除）：VM 为下一个有相同键的对象留着最多 2048 个普通对象的 shape（shape 是引擎的一条记录，记着一个对象有哪些键、按什么顺序）。[详情](../internals/changes/go-api.md#setshapecache-and-defaultshapecache)

## 源码和时间

- **`Options.Strip`** 和 `type Strip`（v0.26.17 时是 `VM.SetStrip(s)`，改成选项：v0.36.0）：`StripSource` 编译函数时不带源码，所以它们的 `toString` 显示 `[native code]`，`StripDebug` 去掉行号和列号。[详情](../internals/changes/go-api.md#setstrip)
- **`VM.EvalFileValue(ctx, name, javascript)`**（v0.31.0 时叫 `EvalFile`，只跑脚本和改名：v0.36.0）：把 `name` 当作脚本文件名的 `EvalValue`，所以它的栈帧和语法错误写的是 `repro.js:1:31`，而其他 eval 的都写 `<eval>`。名字会被整理成一行合法的 UTF-8，最多 1,024 字节，整理后会变的 `EvalModule` 名字会报错。[详情](../internals/changes/go-api.md#evalfile-gives-a-script-a-file-name)
- **`//# sourceURL=NAME` 注释**（v0.33.9）：从源码编译的代码，不管是 `Eval`、`EvalFileValue`、`eval`，还是 `new Function` 以及异步函数和生成器的构造函数编译的，都把 `NAME` 当作它在栈帧里的文件名，注释之后才发现的语法错误也用这个名字，和 V8 一样。所以 Vite 的 ModuleRunner 用 `new AsyncFunction` 跑的模块，栈里显示的是它的路径，不再是 `<input>`。在显示出来的名字上，注释比 `EvalFileValue` 给的名字优先，模块也一样，但只在显示上：`import.meta` 和 `import()` 解析相对路径用的仍是模块名或 `EvalFileValue` 给的名字，和 V8 一样。和 V8 一样，最后一条这样的注释算数，旧写法 `//@` 也能用，行号还是引擎编译的那份源码的行号：`new Function` 的函数体从第 3 行开始。`NAME` 的整理方式和 `EvalFileValue` 整理名字的一样。[quickjs.c](../../engine/quickjs.c)（`js_parse_source_url`）
- **`VM.SetClock(now)` 和 `VM.Now()`**（v0.28.2）：设置和读取 VM 的当前时间，Date、Intl 和 Temporal 都从这里读。传 nil 恢复成真实的时钟。`Options.Clock` 给新建的 VM 设第一个时钟（v0.36.0）。[详情](../internals/changes/time-and-intl.md#one-wall-clock-per-vm)
- **`Temporal`**（v0.27.0）：包括 V8 提供的每个类型和方法，由 go-intl 在 Go 里计算，内置 ICU 的 tz 2026e 时区，所以从不读主机的 zoneinfo。`Temporal.Now` 读 VM 的时钟。[详情](../internals/changes/temporal.md)
- **`URL` 和 `URLSearchParams`**（v0.30.3）：完整实现标准，在 Go 里解析。core-js 发现原生的 URL 通过了它的检查，就什么也不装，所以带着 core-js 的打包文件不用改。它接受的字符串最多 65,536 个 UTF-16 码元，所以一次 Go 调用只要几毫秒：超过这个长度，输入就不算 URL，查询字符串里的名字或值会是 `RangeError`。URL 是 VM 里的对象，受 VM 的内存上限约束，停下会在下一次调用或检查时结束脚本。和 Node 24（ada）不一样的地方，这里按标准来：它检查域名的 Bidi 规则，ASCII 的 `xn--` 标签保持原样，带 `#` 的输入遇到路径不透明（opaque path）的 base 时解析失败，没有 host 的 URL 在 `host` 设为空值时得到空的 host。[详情](../internals/changes/url.md#url-and-urlsearchparams-on-a-go-parser)
- **`URL` 第一次用到时才建**（v0.33.10）：脚本第一次用到 `URL` 或 `URLSearchParams` 时，才把两个类建出来，所以从不用它们的 VM 省下约 0.7 ms。第一次碰到时内存或栈不够，或者被停下，会像别的调用一样失败，下一次再建。[url.go](../../url.go)
- **每个 VM 都带 `Intl`、`Temporal`、`URL` 和 `URLSearchParams`**（v0.34.0）：`NewVM` 给每个 VM 这四样，每样在脚本第一次用到时才建，`toLocaleString` 等接受语言环境的方法用 `Intl`。在 AMD EPYC 7B13 上 `NewVM` 加 `Close` 要 618 µs，不带它们的 VM 是 362 µs，v0.33.10 调三个 `Register` 的是 639 µs。包 `intl`、`temporal`、`url` 的 `Register` 什么也不做，返回 nil。`intl.TimeZone` 和 `temporal.Clock` 已删除，改用 `Options.TimeZone` 和 `VM.SetClock`。[vm.go](../../vm.go)
- **`Options.TimeZone`**（v0.34.0 时是 `VM.SetTimeZone(name)`，改成选项：v0.36.0）：`Intl` 和 `Temporal.Now` 的默认时区，用 IANA 名字，默认 UTC，传 `""` 也是 UTC。名字不认识时 `NewVM` 返回错误。[intl.go](../../intl.go)
- **构建标签 `beastjs_nointl`**（v0.34.0）：二进制里不含 `Intl` 和 `Temporal` 的代码和数据。VM 有 `URL` 和 `URLSearchParams`，没有 `Intl` 和 `Temporal`，`Options` 里给 `TimeZone` 会是错误。只 import 包 `beastjs` 的程序在 linux/amd64 上，带这个标签是 8.5 MB，不带是 20.3 MB。[nointl.go](../../nointl.go)
- **删除包 `intl`、`temporal` 和 `url`**（v0.35.0）：它们的 `Register` 从 v0.34.0 起就什么也不做，这次随包一起删掉。删掉这些调用和 import 即可：`NewVM` 已经给每个 VM 装好它们原来装的东西。

## 让 React 渲染更快

包 `tifa` 只为 tifa 服务：它的名字和行为跟着 tifa 构建的打包文件走，也随它们改变。下面每个函数都用 C 写在引擎里，替 React 或 emotion 里一个调用很频繁的函数做它的工作。`tifa.Register` 或 `tifa.RegisterHook` 定义它们之前，全局对象上什么也没有。原来用任意名字定义它们的 `VM` 方法 `RegisterEscapeText`、`RegisterCopyProps`、`RegisterStartTag`、`RegisterEndTag` 和 `NewMurmur2Function` 都删掉了（v0.36.0）。

- **`__tifa_escape`**（v0.29.2）：像 React DOM 的字符串渲染器那样为 HTML 转义文本（`&`、`<`、`>`、`"` 和 `'` 变成实体，参数像 `"" + text` 那样变成字符串）。tifa 用上它之后，示例商店的页面渲染时间是原来的 0.974，bench 页面是 0.938。[详情](../internals/changes/go-api.md#registerescapetext)
- **`__tifa_copy_props`**（v0.29.3）：替 React 的 `createElement` 和 `cloneElement` 做那个把 config 的键复制到元素 props 里的循环的工作。只有它的结果不可能和那个循环不同时，它才复制，其他任何 config 它都返回 `false`，脚本再把这个 config 交给那个循环。tifa 用上它之后，示例商店的页面渲染时间是原来的 0.988 和 0.989，MUI 页面是 0.980。[详情](../internals/changes/go-api.md#registercopyprops)
- **`__tifa_start_tag` 和 `__tifa_end_tag`**（v0.29.10）：像 React DOM 服务端渲染器在 `pushStartGenericElement` 里那样，写出元素的开始标签，带上它的属性、样式和文本，并像 `endChunkForTag` 那样给出结束标签。只有 React 的函数不可能写出别的内容时，开始标签函数才写，其他调用它都返回调用方传入的 `decline` 对象，脚本再把这次调用交给 React。在 tifa 示例页面一次渲染的开始和结束标签上，它们执行的指令约为 React 那几个函数的五分之一。第七个参数是模式，它让开始标签函数像 React DOM 的 `pushSelfClosing` 那样写 `img` 和空元素（void element），像 `pushStartInstance` 那样写 `input` 和内联的 `style`（v0.31.2）。[详情](../internals/changes/go-api.md#registerstarttag-and-registerendtag)
- **`__tifa_murmur2__`**（v0.31.2）：像 @emotion/hash 的 `murmur2` 那样对字符串求哈希，其他输入都返回 `undefined`，前面先检查页面没有替换 `String.prototype.charCodeAt` 或 `Number.prototype.toString`。[详情](../../murmur2.go)
- **包 `tifa`**（v0.31.1）：`tifa.Register(vm)` 把 VM 设置成 tifa 设置它池里每个 VM 的样子：装上它的打包文件要用的、名字是 `__tifa_*` 的那些函数，上面这几个也在其中，`tifa.RegisterHook(vm, name)` 只定义其中一个。[详情](../internals/changes/go-api.md#package-tifa)

## 不写 Go

- **`beastjs` 命令**（v0.31.0）：在这个引擎里运行一个 JavaScript 文件，设置和 tifa 一样（Intl、Temporal、URL），带有 `print`、`console.log`，以及一定生效的超时和内存上限：用来展示一个脚本遇到的问题，或者不写 Go 就跑一个脚本。每个 GitHub release 都带有预先构建好的版本，覆盖 linux 和 darwin 的 amd64 与 arm64，以及 windows/amd64，从 v0.31.12 起也有 windows/arm64。[详情](command.zh-CN.md)
