---
summary: '怎样用 beastjs 在 Go 程序里运行 JavaScript：安装、创建 VM、用 Eval 和 Call 运行代码、把结果读成 Go 值、关闭 VM'
description: '安装 beastjs 并在 Go 里运行 JavaScript：创建 VM、执行代码、调用函数、读取结果和处理错误。纯 Go，不需要 cgo 和 Node。'
audience: app
order: 1
translatedFrom: 70ec9616f0d2
read_when:
  - 刚开始用 beastjs，想在 Go 程序里运行 JavaScript
  - 想知道 VM 是什么、Eval 和 Call 返回什么，或者一个 VM 能不能给多个 goroutine 用
  - 在找一个不需要 cgo、也不需要 Node 进程的、能在 Go 里运行 JavaScript 的库
---

# 在 Go 里运行 JavaScript {#run-javascript-in-go}

beastjs 是给 Go 程序用的 JavaScript 引擎。你把 JavaScript 当字符串交给它，它在你的 Go 进程里运行，再把结果作为 Go 值还给你。它是纯 Go：不用 cgo，不用 C 编译器，没有 Node 进程，也没有共享库，所以 `go build` 和交叉编译都和普通 Go 代码一样。它运行现代 JavaScript（ES2023、模块、async 函数、`Proxy`、`BigInt`），并内置 `Intl`、`Temporal` 和 `URL`。

## 安装 {#install}

```sh
go get github.com/liustack/beastjs
```

需要 Go 1.26.6 到 Go 1.27 的任意补丁版本，支持 linux、darwin 和 windows 的 amd64 与 arm64（见 [Go 版本](go-versions.zh-CN.md)）。想先试一个脚本、不写 Go，可以用 [`beastjs` 命令](command.zh-CN.md)。

## 第一个程序 {#a-first-program}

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

`NewVM(nil)` 用默认设置创建 VM。`Eval` 运行一段脚本，返回最后一个表达式的值。`Call` 调用脚本里定义的函数或 `Math.max` 这样的内建函数，参数是 Go 值。抛出的异常就是返回的 `error`，这里是 `TypeError: cannot read property 'x' of null`。

## VM 是什么 {#what-a-vm-is}

VM 是一个独立的 JavaScript 世界：有自己的全局对象、自己的内存和自己的一份内建对象。脚本在顶层定义的 `var`、`let`、`function` 和 `class` 都留在 VM 里，下一次 `Eval` 或 `Call` 能看到。两个 VM 之间什么都不共享。

- **同一时刻只有一个 goroutine。** 一个 VM 同一时刻只运行一个调用。如果第二个 goroutine 在 VM 忙的时候调用它，调用会 panic，信息里会说明原因。想在多个 goroutine 里运行 JavaScript，就给每个 goroutine 一个自己的 VM，或者用一个 VM 池，见[同时用很多个 VM](../guides/many-vms-and-pools.zh-CN.md)。
- **用完要关。** `Close` 释放 VM 占用的全部内存。调用两次也没问题，所以显式 `Close` 之后再 `defer vm.Close()` 不会出错。`Close` 之后，每个返回 error 的方法返回的 error 都匹配 `beastjs.ErrClosed`。
- **有上限。** 新 VM 的一次调用最多运行 10 秒，最多占用 128 MiB，脚本超出就以错误结束，不管它捕获了什么。想修改，见[超时和内存上限](../guides/timeouts-and-memory-limits.zh-CN.md)。

## 读取结果 {#read-the-result}

`Eval` 和 `Call` 返回 `any`。JavaScript 的数字永远是 `float64`，所以 `1 + 2` 是 `float64(3)`。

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

	for _, js := range []string{`42`, `'text'`, `true`, `null`, `undefined`, `({name: 'beastjs', tags: ['go', 'js']})`} {
		v, err := vm.Eval(context.Background(), js)
		fmt.Printf("%-42s %-18T %v %v\n", js, v, v, err)
	}

	v, _ := vm.Eval(context.Background(), `({name: 'beastjs', tags: ['go', 'js']})`)
	var lib struct {
		Name string   `json:"name"`
		Tags []string `json:"tags"`
	}
	if err := v.(*beastjs.Object).Into(&lib); err != nil {
		log.Fatal(err)
	}
	fmt.Printf("%+v\n", lib)
}
```
```text
42                                         float64            42 <nil>
'text'                                     string             text <nil>
true                                       bool               true <nil>
null                                       <nil>              <nil> <nil>
undefined                                  beastjs.Undefined  undefined <nil>
({name: 'beastjs', tags: ['go', 'js']})    *beastjs.Object    {"name":"beastjs","tags":["go","js"]} <nil>
{Name:beastjs Tags:[go js]}
```

对象和数组回来时是 `*beastjs.Object`，里面存的是它的 JSON。像 `json.Unmarshal` 那样用 `Into` 读取，或者直接打印。[在 Go 和 JavaScript 之间传值](../guides/passing-values.zh-CN.md)讲了双向的每一种类型，也讲了 `Value` 类型：需要保留一个 JavaScript 对象并再次使用时用它。

## 接下来读什么 {#where-to-go-next}

- 让 JavaScript 调用你的 Go 函数：[在 JavaScript 里调用 Go 函数](../guides/calling-go-from-javascript.zh-CN.md)。
- 停住死循环或吃光内存的脚本：[超时和内存上限](../guides/timeouts-and-memory-limits.zh-CN.md)。
- 看懂脚本哪里出了错：[错误和调用栈](../guides/errors-and-stack-traces.zh-CN.md)。
- 运行 npm 上的代码：[在 Go 里运行 npm 包](../guides/npm-packages-and-modules.zh-CN.md)。
- 把 React 渲染成 HTML：[在 Go 里把 React 渲染成 HTML](../guides/render-react.zh-CN.md)。
- 查某个函数：[API 参考](../reference/api.zh-CN.md)。
