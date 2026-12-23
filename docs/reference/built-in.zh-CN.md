---
summary: 'beastjs 的 VM 里内置了什么（语言本身、Intl、Temporal、URL、TextEncoder 和 TextDecoder、时钟、fmt 包），又有意没有什么（console、定时器、fetch、fs、require、process、Buffer、atob 等），以及每一项该怎么办'
description: '了解 beastjs 的 VM 有什么，比如 URL 和 TextEncoder，又缺什么：console、setTimeout、fetch 等。'
audience: app
order: 2
translatedFrom: 0824d521d541
read_when:
  - 脚本报错 is not defined，比如 console、setTimeout、fetch、atob、require 或 process
  - 想知道 beastjs 的 VM 支持哪些 JavaScript 特性、语言环境和时区
  - 想知道 beastjs 的 VM 有没有 URL、TextEncoder 或 TextDecoder，以及它们支持哪些编码
  - 想把 Intl 和 Temporal 去掉，让二进制文件变小
  - 想知道 Date、Intl 和 Temporal 的时间和时区是从哪来的
---

# 内置了什么、没有什么 {#what-is-built-in-and-what-is-left-out}

beastjs 的 VM 是一个 JavaScript 引擎，仅此而已。它有语言本身、语言的标准库，以及几个不需要宿主的 Web 标准。凡是要和外界打交道的东西它都没有：没有 `console`，没有定时器，没有网络，没有文件。本页把两边都列出来。

## 内置的东西 {#what-is-built-in}

- **语言本身。** ES2023，包括模块、`async` 函数和生成器、`Proxy`、`BigInt`、类型化数组、`WeakRef` 和 `FinalizationRegistry`。也有一些更新的方法，比如 `Object.groupBy`、`Array.prototype.toSorted`、`Promise.withResolvers`、`Set.prototype.union` 和 `Float16Array`。
- **`Intl`**，Chromium 有的每种语言环境都有：`NumberFormat`、`DateTimeFormat`、`Collator`、`PluralRules`、`RelativeTimeFormat`、`ListFormat`、`Segmenter`、`DisplayNames` 等等。`toLocaleString` 系列方法和 `localeCompare` 都用它，没给语言环境时用 `en-US`。
- **`Temporal`**，V8 提供的每个类型和方法都有。
- **`URL` 和 `URLSearchParams`**，完整的标准，在 Go 里解析。
- **`TextEncoder` 和 `TextDecoder`**，`encodeInto`、`stream`、`fatal` 和 `ignoreBOM` 都有。它们读写 UTF-8，`TextDecoder` 还能读 windows-1252，也就是 Encoding 标准里 `'ascii'`、`'latin1'` 和 `'iso-8859-1'` 指的那种编码。给 `new TextDecoder` 其他编码的名字，比如 `'utf-16le'`，会抛出 `RangeError`。没有 `TextEncoderStream` 和 `TextDecoderStream` 这两个流。

后面四项都在脚本第一次碰到时才创建，所以从不用它们的 VM 只为名字付出代价。

```go
package main

import (
	"context"
	"fmt"
	"log"

	"github.com/liustack/beastjs"
)

func main() {
	vm, err := beastjs.NewVM(&beastjs.Options{TimeZone: "Europe/Berlin"})
	if err != nil {
		log.Fatal(err)
	}
	defer vm.Close()

	for _, js := range []string{
		`new Intl.NumberFormat('de-DE', {style: 'currency', currency: 'EUR'}).format(1234.5)`,
		`new Intl.DateTimeFormat('en-US', {dateStyle: 'long'}).format(new Date(0))`,
		`new Date(0).toLocaleString('ja-JP')`,
		`['ä', 'a', 'z'].sort(new Intl.Collator('de').compare).join('')`,
		`Temporal.PlainDate.from('2026-12-20').add({days: 12}).toString()`,
		`Temporal.Now.timeZoneId()`,
		`new URL('../a?b=1#c', 'https://example.com/x/y/z').href`,
		`new URLSearchParams({q: 'go js', n: '2'}).toString()`,
		`new TextEncoder().encode('5 €').join()`,
		`new TextDecoder().decode(new Uint8Array([53, 32, 226, 130, 172]))`,
		`Object.groupBy([1, 2, 3], (n) => (n % 2 ? 'odd' : 'even')).odd.length`,
		`[3, 1, 2].toSorted().join()`,
	} {
		v, err := vm.Eval(context.Background(), js)
		fmt.Printf("%-84s %v %v\n", js, v, err)
	}
}
```
```text
new Intl.NumberFormat('de-DE', {style: 'currency', currency: 'EUR'}).format(1234.5)  1.234,50 € <nil>
new Intl.DateTimeFormat('en-US', {dateStyle: 'long'}).format(new Date(0))            January 1, 1970 <nil>
new Date(0).toLocaleString('ja-JP')                                                  1970/1/1 1:00:00 <nil>
['ä', 'a', 'z'].sort(new Intl.Collator('de').compare).join('')                       aäz <nil>
Temporal.PlainDate.from('2026-12-20').add({days: 12}).toString()                     2027-01-01 <nil>
Temporal.Now.timeZoneId()                                                            Europe/Berlin <nil>
new URL('../a?b=1#c', 'https://example.com/x/y/z').href                              https://example.com/x/a?b=1#c <nil>
new URLSearchParams({q: 'go js', n: '2'}).toString()                                 q=go+js&n=2 <nil>
new TextEncoder().encode('5 €').join()                                               53,32,226,130,172 <nil>
new TextDecoder().decode(new Uint8Array([53, 32, 226, 130, 172]))                    5 € <nil>
Object.groupBy([1, 2, 3], (n) => (n % 2 ? 'odd' : 'even')).odd.length                2 <nil>
[3, 1, 2].toSorted().join()                                                          1,2,3 <nil>
```

### 时区和时钟 {#time-zones-and-the-clock}

时区数据内置在二进制里，所以宿主的 zoneinfo 和 `TZ` 变量从不被读取，页面在每台机器上渲染的结果都一样。

- **`Options.TimeZone`** 是 `Intl` 和 `Temporal.Now` 的默认时区，比如 `"Europe/Berlin"`。默认是 `"UTC"`。不管你设什么，`Date` 的本地时间都是 UTC，所以 `new Date().getHours()` 是 UTC 的小时。
- **`Options.Clock`**，或者在两次调用之间用 `vm.SetClock(now)`，是 VM 的挂钟：`Date.now()`、`new Date()`、`Intl` 的当前时间和 `Temporal.Now` 都读它。测试里可以设成固定时间，或者设成请求开始的时间。`vm.Now()` 读取它。时钟函数不能阻塞，如果几个 VM 共用它，它必须能被并发调用。

### 去掉 Intl 和 Temporal {#leave-intl-and-temporal-out}

`Intl` 和 `Temporal` 带着很大的语言环境表和时区表。用构建标签 `beastjs_nointl` 构建，会把它们的代码和数据从二进制里去掉：

```sh
go build -tags beastjs_nointl ./...
```

一个只导入 `beastjs` 包的程序，在 linux/amd64、Go 1.27.5 下构建，带这个标签是 10.5 MiB，不带是 22.8 MiB。VM 仍然有 `URL`、`URLSearchParams`、`TextEncoder` 和 `TextDecoder`。这样构建时，`Options.TimeZone` 是错误，`toLocaleString`、`toLocaleDateString`、`toLocaleTimeString`、`localeCompare`、`toLocaleUpperCase` 和 `toLocaleLowerCase` 在你给它们语言环境或选项时会抛出点名这个标签的 `TypeError`。两样都不给时，它们照常回答。

### fmt 包 {#the-fmt-package}

包 `github.com/liustack/beastjs/fmt` 给 VM 提供 Go 的一部分 `fmt`：`fmt.printf`、`fmt.println`、`fmt.sprint` 和 `fmt.sprintf`。这是模块自己提供的、让脚本能打印的办法，按 Go 的格式动词格式化。在你注册它之前，新 VM 上没有它。`Register` 接收要放 `fmt` 的对象，通常是全局对象，`Writer` 选择 `printf` 和 `println` 写到哪里（默认是标准输出）：

```go
package main

import (
	"bytes"
	"context"
	"fmt"
	"log"

	"github.com/liustack/beastjs"
	beastfmt "github.com/liustack/beastjs/fmt"
)

func main() {
	vm, err := beastjs.NewVM(nil)
	if err != nil {
		log.Fatal(err)
	}
	defer vm.Close()

	var out bytes.Buffer
	global := vm.GlobalObject()
	defer global.Free()
	if err := beastfmt.Register(global, beastfmt.Writer(&out)); err != nil {
		log.Fatal(err)
	}

	s, err := vm.Eval(context.Background(), `
fmt.println('written to the buffer', 42);
fmt.sprintf('%05.1f | %x | %q', 3.14159, 255, 'hi')
`)
	fmt.Println(s, err)
	fmt.Printf("buffer: %q\n", out.String())
}
```
```text
003.1 | ff | "hi" <nil>
buffer: "written to the buffer 42\n"
```

`int32` 范围内的整数到了 Go 是 `int`，所以 `%d` 和 `%x` 能接收 `3`。不是整数的数字是 `float64`，所以 `%f` 接收 `3.5`，但不接收 `3`。

## 没有的东西 {#what-is-left-out}

新 VM 里这些都不存在。用到其中任何一个的脚本或库，会以点名它的 `ReferenceError` 失败，比如 `'console' is not defined`。

| 缺少的 | 怎么办 |
| --- | --- |
| `console`、`print` | 用 Go 函数加上：[给脚本一个 console](../guides/calling-go-from-javascript.zh-CN.md#give-scripts-a-console)。`beastjs` 命令有 `print` 和 `console` |
| `setTimeout`、`setInterval`、`setImmediate`、`queueMicrotask` | [脚本想用 setTimeout 的时候](../guides/promises-and-async.zh-CN.md#when-a-script-wants-settimeout) |
| `fetch`、`Request`、`Response`、`Headers`、`XMLHttpRequest`、`WebSocket` | 用 `beastjs.Async` 做的 Go 函数：[会等待的 Go 函数](../guides/promises-and-async.zh-CN.md#go-functions-that-wait) |
| `require`、`module`、`exports`、`process`、`Buffer`、`global`、`fs` | 把代码按浏览器的方式打包：[在 Go 里运行 npm 包](../guides/npm-packages-and-modules.zh-CN.md) |
| `atob`、`btoa`、`structuredClone`、`crypto`、`performance`、`AbortController`、`Event`、`EventTarget`、`MessageChannel`、`DOMException`、流 | npm 上的 polyfill，或者一个替身：[打包文件加载失败的时候](../guides/npm-packages-and-modules.zh-CN.md#when-the-bundle-fails-to-load) |
| `window`、`document`、`navigator`、`location`、`localStorage` | 服务器上没有 |
| `WebAssembly` | 没有 |
| `Array.fromAsync`、`Error.captureStackTrace` | 没有 |
| `import.meta.url` | `import.meta` 存在，但没有 `url` |

VM 不会阻止脚本使用 `eval` 或 `new Function`。它们生成的代码是宽松模式，除非以 `"use strict"` 开头：见[严格模式和宽松模式](strict-and-sloppy.zh-CN.md)。
