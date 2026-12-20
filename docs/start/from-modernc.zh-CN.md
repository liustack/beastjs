---
summary: '把 Go 程序从 modernc.org/quickjs v0.25.0 迁到 github.com/liustack/beastjs 时，哪些地方要改、哪些行为会变'
description: '把 Go 程序从 modernc.org/quickjs 迁到 beastjs：代码和 go.mod 里要改什么，以及之后行为上的变化。'
audience: app
order: 4
translatedFrom: d77cbe54d619
read_when:
  - 把 Go 程序从 modernc.org/quickjs 迁到 github.com/liustack/beastjs
  - 核对哪些 API 或行为和 modernc.org/quickjs v0.25.0 不同
---

# 从 modernc.org/quickjs 迁移 {#moving-from-moderncorgquickjs}

这一页说明原来用 `modernc.org/quickjs` v0.25.0 的 Go 程序，改用 `github.com/liustack/beastjs` 时会遇到什么。

## 代码和 go.mod 里要改的地方 {#what-to-change-in-your-code-and-gomod}

- **导入路径和包名。** `modernc.org/quickjs` 改成 `github.com/liustack/beastjs`，包名从 `quickjs` 改成 `beastjs`。它下面的 `intl` 和 `fmt` 包一起跟着改。引擎就在本模块里，所以 `modernc.org/libquickjs` 从你的 `go.mod` 里去掉。
- **Go 版本。** 本模块需要 Go 1.26.6 或更新的版本，没有核对过的 Go 版本会停在编译阶段（见 [upgrading.md](../internals/upgrading.md#moving-to-a-newer-go)），而 `modernc.org/quickjs` v0.25.0 需要 Go 1.26。
- **只支持六个平台。** 本模块只为 linux、darwin 和 windows 上的 amd64 与 arm64 构建。为其他目标平台构建会报错停下，并在错误里列出支持的平台（[详情](../internals/architecture.md#platforms)）。
- **没有模块加载、shell 辅助函数和阻塞。** `VM.SetModuleLoader`、`VM.SetDefaultModuleLoader` 以及 `ModuleLoaderFunc` 和 `ModuleNormalizeFunc`、`VM.StdAddHelpers`（`console.log`、`print`、`performance.now`、`__loadScript`）还有 `VM.SetCanBlock` 都去掉了。模块只能导入 VM 里已经有的模块，比如用名字 `<eval>` 导入自己，`Atomics.wait` 总是抛错（[详情](../internals/changes/go-api.md#no-module-loader-shell-helpers-or-setcanblock)）。
- **每个调用带一个 context。** `Eval`、`EvalValue`、`Compile`、`Call`、`CallValue`、`Value.Call`、`Await` 以及其他执行脚本或调用函数的方法，第一个参数都是 `context.Context`，它结束时调用就停下。`Value.Get`、`Value.Set`、`Value.Any` 和 `MarshalJSON` 不带 `ctx`，它们运行的 getter 只在 eval 超时时停下。原来什么都不传的地方，传 `context.Background()`（[详情](../reference/api.zh-CN.md#stopping-a-call)）。
- **Go 函数都走 `SetGlobal`。** `VM.RegisterFunc(name, f, wantThis)` 改成 `VM.SetGlobal(name, f)`，`VM.RegisterHostFunc(name, fn)` 改成 `VM.SetGlobal(name, func(args ...any) (any, error) { return fn(args) })`。最后一个结果是 `error` 的函数，现在出错时抛出这个 error，正常时返回其余的结果，`RegisterFunc` 原来把所有结果放进一个数组返回，error 变成字符串或 null：脚本里 `const [v, err] = f()` 这样的写法要改成 `try` 和 `catch`。要用 `this` 的函数改为接收 `beastjs.Args`，从 `Args.This` 读，写成 `func(a beastjs.Args) (beastjs.Value, error)`（[详情](../reference/api.zh-CN.md#calling-go-from-javascript)）。
- **脚本和模块各有各的方法。** `Eval` 和 `EvalValue` 不再带 flags，只跑脚本，常量 `EvalGlobal` 和 `EvalModule` 删掉了。`VM.EvalModule(ctx, name, js)` 把一个模块跑到结束，顶层 `await` 也算在内，返回它抛出的错误。`Compile(ctx, name, js)` 和 `CompileModule` 返回 `*SharedBytecode`，用 `EvalBytecode(ctx, b)` 运行，要存盘的字节由 `SharedBytecode.Bytes` 给出。`EvalBytecodeValue`、`EvalThis` 和 `EvalThisValue` 删掉了（[详情](../reference/api.zh-CN.md#values-scripts-and-modules)）。
- **按名字读写属性。** `Atom`、`NewAtom`、`Value.Property`，以及 `VM` 和 `Value` 上的 `GetProperty`、`GetPropertyValue`、`SetProperty`、`SetPropertyValue` 都删掉了：改用 `v.Get(name)`、`v.GetValue(name)` 和 `v.Set(name, x)`。`NewObjectValue` 改名为 `NewObject`，`UndefinedValue` 改用零值 `beastjs.Value{}`，比如作为 `Value.Call` 的 `this`。
- **promise。** `ExecutePendingJobs` 改成 `RunUntilIdle(ctx)`，它还会等还在进行的 `Async` 函数，只返回一个 error。`Value.Then` 和 `NewPromiseCapability` 删掉了：等一个 promise 用 `Await`，从 Go 兑现或拒绝一个 promise 用 `Async` 函数。
- **字节数用 `int64`，没有 `Version` 了。** `SetGCThreshold` 接受 `int64` 并返回 error：用 `NoLimit` 代替 `^uintptr(0)`，其他负数会报错。`Version` 删掉了：存下来的字节码用模块的版本当缓存键，版本从 `runtime/debug.ReadBuildInfo` 读，因为字节码只能在生成它的那个版本里载入。`Unsupported` 打印出来是 `unsupported javascript type`。
- **只有返回给你的 `Value` 才要你释放。** 你传给方法的 `Value` 还是你的，`fmt.Register` 也不再释放传给它的对象：传全局对象本身，不传它的 `Dup`（[详情](../reference/api.zh-CN.md#values-scripts-and-modules)）。

## 行为上的变化 {#what-behaves-differently}

- **本地时间是 UTC。** 不管进程里的 `TZ` 设成什么，每个 VM 里脚本看到的本地时间都是 UTC。要显示别的时区，向 `Intl` 指明时区名，或者用 `Options.TimeZone` 给 VM 设一个（[详情](../internals/changes/time-and-intl.md#local-time-is-utc-in-every-vm)）。
- **所有语言环境的 Intl。** 每个 VM 都带支持 Chromium 每一种语言环境的 `Intl`，而 `modernc.org/quickjs` 只格式化 en-US。程序会把语言环境数据和对应的许可声明编进去，用标签 `beastjs_nointl` 构建时除外（[详情](../internals/changes/time-and-intl.md#intl-in-every-locale-chromium-has)）。
- **语言环境要有 Intl。** 用标签 `beastjs_nointl` 构建时，`toLocaleString` 和其他接受语言环境或选项的方法收到其中任何一样就抛 `TypeError`，而 `modernc.org/quickjs` 会忽略它们，按 en-US 格式化。
- **新建的 VM 带着上限。** `NewVM` 给 VM 设 128 MiB 的内存上限和 10 秒的 eval 超时（`DefaultMemoryLimit`、`DefaultTimeout`），而 `modernc.org/quickjs` 什么都不设。需要更多的程序给 `NewVM` 一个 `Options`，写上别的 `MemoryLimit` 和 `Timeout`，用 `NoLimit` 去掉其中一个上限。之后要改时限，用 `SetTimeout`，它只收大于 0 的时长或 `NoLimit`。
- **上限到了就结束调用。** 调用的 `ctx` 结束、eval 超时和内存耗尽都不能再被脚本捕获，不管是靠 `catch`、promise、迭代器还是 Go 函数（[详情](../internals/changes/uncatchable.md)）。
- **错误给出的信息更多。** 用 `errors.Is` 对 `ErrOutOfMemory`、`ErrInterrupted`、`ErrBroken` 和 `ErrClosed` 判断调用为什么结束（[详情](../reference/api.zh-CN.md#errors)）。无法转换的字符串会返回错误，不再返回 `""`。在 Go 里创建的 `*Error`，它的 `Error()` 返回 `Name: Message`，不再是空字符串（[详情](../internals/changes/go-api.md#error-of-an-error-made-in-go)）。
- **数是 `float64`。** JavaScript 的数交给 `any` 时，比如 `Eval` 和 `Call` 的结果或者类型为 `any` 的参数，一律是 `float64`，和 encoding/json 一样，`modernc.org/quickjs` 则把引擎按整数存的整数给成 `int`。Go 函数里其他类型的参数按自己的类型转换：`func(n int)` 收 `16` 和 `0.5 * 32` 都行（[详情](../reference/api.zh-CN.md#calling-go-from-javascript)）。
- **字符串。** 从 JavaScript 拿到的 Go 字符串总是合法的 UTF-8，从 Go 传入的非法 UTF-8 每个字节会变成一个 U+FFFD（[详情](../internals/changes/go-api.md#valid-utf-8-for-lone-surrogates)）。
- **两个 goroutine 同时用一个 VM 会 panic。** 另一个 goroutine 正在 VM 里跑调用时，新开始的调用会 panic，panic 的话说明原因，正在跑的调用照常继续。JavaScript 在等一个 Go 函数返回时，另一个 goroutine 的调用不一定能发现，这时会发生什么没有定义。`modernc.org/quickjs` 把这件事留给程序自己管。
- **panic。** 引擎自身发生 panic，或者 Go 函数调用了 `runtime.Goexit`，这个 VM 之后只能用来 `Close`（[详情](../internals/changes/uncatchable.md#a-panic-in-a-go-function)）。
- **无限递归**会抛出 `RangeError`，不再让整个进程崩溃（[详情](../internals/changes/errors-and-stacks.md#endless-recursion-throws-rangeerror)）。
- **换了引擎。** 引擎是编译成 Go 汇编的 C 代码，以前是翻译成 Go 的 QuickJS。脚本给出的结果一样，递归按调用次数限制（默认 5000，最多 10000），JSON 最多嵌套 2000 层（[详情](../internals/changes/c-engine.md)）。
- **引擎里没有 std、os 和 Worker。** 引擎去掉了 QuickJS shell 里 Go API 从未用到的部分：没有 `js_init_module_std`、`js_init_module_os`、`js_std_loop` 和 `js_std_init_handlers`。模块的字节码和以前一样可用，程序体积小了几百 KB（[详情](../internals/changes/trimmed.md)）。

## 新增的内容 {#what-is-new}

`NewVM`、`Eval`、`Call` 和 `Value` 之外的 Go API 都在 [api.zh-CN.md](../reference/api.zh-CN.md) 里，每个函数都写了是哪个版本加入的。

每个版本的全部改动见 [更新日志](../../CHANGELOG.md)。
