---
summary: 'beastjs 是什么，适合谁，一个在 Go 里运行 JavaScript 的第一个程序，文档怎样分组，以及从哪里开始'
description: 'beastjs 是纯 Go 的 JavaScript 引擎，不用 cgo 也不用 Node。了解它，跑通第一个程序，知道接着读什么。'
audience: app
order: 1
translatedFrom: 723e1336e8fc
read_when:
  - '在找一个不用 cgo、不用 Node 进程的 Go JavaScript 引擎'
  - '第一次接触 beastjs，想知道它是什么、适不适合自己'
  - '不知道先读哪一篇文档，或者想找某个主题在哪里'
---

# beastjs 文档 {#beastjs-docs}

beastjs 是渲染 React 最快的纯 Go JS 引擎。你的 Go 服务自己渲染 React 页面：同样的代码比 C 版 QuickJS 还快，一个静态二进制，不用 cgo，旁边也不用跑 Node。

给需要在 Go 程序里跑 JavaScript 的场景用，比如在服务端渲染 React。引擎支持 ES2023（模块、异步生成器、Proxy、BigInt），`Intl` 覆盖 Chromium 的全部语言，还有 `Temporal`，两者都是内置的。它为 [tifa](https://github.com/liustack/tifa) 而做，tifa 是一个渲染 React 页面的 Go 框架。

它是引擎，不是 Node：没有 `require`、`fs`、`process`。npm 上的代码按浏览器的方式打包后就能原样运行，React 就是这样。

## 先看一眼 {#a-first-look}

```sh
go get github.com/liustack/beastjs
```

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

	// Eval runs a script and returns the value of its last expression.
	sum, err := vm.Eval(ctx, `1 + 2`)
	fmt.Printf("%T %v %v\n", sum, sum, err)

	// What a script defines stays in the VM for the next call.
	if _, err := vm.Eval(ctx, `function greet(name) { return 'Hello, ' + name + '!' }`); err != nil {
		log.Fatal(err)
	}
	msg, err := vm.Call(ctx, "greet", "Go")
	fmt.Println(msg, err)

	// An exception is the error of the call.
	_, err = vm.Eval(ctx, `null.x`)
	fmt.Println(err)
}
```

```text
float64 3 <nil>
Hello, Go! <nil>
TypeError: cannot read property 'x' of null
```

`NewVM` 创建一个 VM，`Eval` 运行一段脚本并返回它最后一个表达式的值，`Call` 调用脚本里定义的函数。脚本抛出的异常会作为 `error` 返回。一个 VM 同一时刻只运行一个调用，所以让每个 goroutine 用自己的 VM，或者放进一个池里。

## 文档怎样分组 {#how-the-docs-are-organized}

- [开始](run-javascript-in-go.zh-CN.md)：在 Go 里运行第一段 JavaScript，选好构建用的 Go 版本，不写 Go 也能用 `beastjs` 命令跑脚本，以及把程序从 modernc.org/quickjs 迁过来。
- [指南](../guides/passing-values.zh-CN.md)：在 Go 和 JavaScript 之间传值，让脚本调用 Go，停住失控的代码，读懂错误，使用 promise，运行 npm 包，在 goroutine 之间分担工作，运行不可信的代码，以及渲染 React。
- [参考](../reference/api.zh-CN.md)：按任务查 Go API、VM 里内置了什么和没有什么、宽松代码和 Node 不一样的地方，以及引擎和其他引擎的对比。

## 先要知道什么 {#what-you-should-know-first}

- **Go。** beastjs 是一个 Go 模块，你在 Go 代码里调用它。它支持 Go 1.26.6 到 Go 1.27 的所有补丁版本，支持 linux、darwin 和 windows 的 amd64 与 arm64。
- **不用 cgo，也不用 C 编译器。** `CGO_ENABLED=0` 就能构建，和普通 Go 代码一样交叉编译。Go 出新的小版本时会怎样，见 [Go 版本](go-versions.zh-CN.md)。
- **按浏览器方式打包的 JavaScript。** beastjs 是引擎，不是 Node。npm 上的代码按浏览器的方式打包后就能原样运行，React 就是这样。

## 下一步 {#next-steps}

- [在 Go 里运行 JavaScript](run-javascript-in-go.zh-CN.md)：安装、创建 VM、用 `Eval` 和 `Call` 运行代码并读取结果。
- [在 Go 和 JavaScript 之间传值](../guides/passing-values.zh-CN.md)：结构体、map、数字和字符串怎样跨过去。
- [在 Go 里把 React 渲染成 HTML](../guides/render-react.zh-CN.md)：在 Go 服务器上渲染 React 页面。
- [beastjs Go API 参考](../reference/api.zh-CN.md)：找到做某件事的 Go 函数。
