---
summary: '怎样用 beastjs 在 Go 里读 JavaScript 异常：Error 类型和它的字段，调用栈，给脚本和模块起文件名，语法错误，从 Go 抛出的错误，以及脚本已经捕获的错误'
description: '用 beastjs 在 Go 里读取 JavaScript 错误：取得异常的 name、message 和调用栈，给脚本起名字，并从 Go 抛出错误。'
audience: app
order: 4
translatedFrom: 1b1a0849addc
read_when:
  - 脚本抛出了异常，Go 程序需要错误的 name、message 或调用栈
  - 调用栈里写的是 <eval>，而不是文件名
  - 要报告 JavaScript 语法错误的行号和列号
  - 要从 Go 函数里抛出某种特定的错误，比如 RangeError
---

# 在 Go 里读取 JavaScript 错误和调用栈 {#read-javascript-errors-and-stack-traces-in-go}

脚本抛出异常、又没有人捕获时，调用会返回一个 `error`。它的类型是 `*beastjs.Error`，用 `errors.As` 就能找到它。它带着 JavaScript 对这个异常所知道的一切。

## 读取异常 {#read-the-exception}

```go
package main

import (
	"context"
	"errors"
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

	// EvalFileValue names the script, so its stack says where the error is.
	script := `function load() {
  throw new RangeError('too big')
}
function run() { load() }
run()`
	_, err = vm.EvalFileValue(ctx, "app/main.js", script)

	var e *beastjs.Error
	if errors.As(err, &e) {
		fmt.Printf("name: %s\nmessage: %s\nstack:\n%s\n", e.Name, e.Message, e.Stack)
	}

	// A syntax error has no stack, but it has a place.
	_, err = vm.EvalFileValue(ctx, "broken.js", "let a = ;\n")
	if errors.As(err, &e) {
		fmt.Printf("%s: %s (%s line %d, column %d)\n", e.Name, e.Message, e.FileName, e.LineNumber, e.ColumnNumber)
	}

	// A script can throw any value. Name and Message are empty for a number.
	_, err = vm.Eval(ctx, `throw 42`)
	if errors.As(err, &e) {
		fmt.Printf("name=%q message=%q text=%q\n", e.Name, e.Message, err.Error())
	}

	// Eval has no file name: the stack says <eval>.
	_, err = vm.Eval(ctx, "\n\nundefinedFunction()")
	if errors.As(err, &e) {
		fmt.Printf("%s: %s\n%s", e.Name, e.Message, e.Stack)
	}
}
```
```text
name: RangeError
message: too big
stack:
    at load (app/main.js:2:23)
    at run (app/main.js:4:22)
    at <eval> (app/main.js:5:4)

SyntaxError: unexpected token in expression: ';' (broken.js line 1, column 9)
name="" message="" text="42"
ReferenceError: 'undefinedFunction' is not defined
    at <eval> (<eval>:3:1)
```

`*beastjs.Error` 有这些字段：

| 字段 | 内容 |
| --- | --- |
| `Name` | 异常的 `name`，比如 `TypeError`。脚本抛出的不是对象时为空，比如 `throw 42` |
| `Message` | 异常的 `message`，同样的情况下为空 |
| `Stack` | `stack` 属性：每次调用一行，`at function (file:line:column)` |
| `FileName`、`LineNumber`、`ColumnNumber` | **语法错误**的位置。只有语法错误会设置：已经运行过的脚本抛出的错误，位置在 `Stack` 里 |

`err.Error()` 是 `Name: Message` 加上调用栈，和引擎写出来的一样。`throw 42` 的结果是 `42`，其他不是 error 的抛出值，结果是该值转成的字符串。

你的 Go 代码自己做出来的 JavaScript 错误，比如 `&beastjs.Error{Name: "RangeError", Message: "..."}`，打印出来是 `RangeError: ...`，没有调用栈。

## 给脚本起名字 {#name-your-scripts}

`Eval` 没有文件名，所以它的调用栈写的是 `<eval>`。用 `EvalFileValue(ctx, name, js)` 给脚本起名字（不会读磁盘），`EvalModule(ctx, name, js)` 用第一个参数给模块起名字。这个名字会出现在每一行调用栈和语法错误里。它会被整理成一行合法的 UTF-8，最长 1024 字节。记得释放 `EvalFileValue` 返回的 `Value`。

代码末尾的注释 `//# sourceURL=NAME` 会在调用栈里给这段代码起名字。它对脚本有效，对脚本用 `eval` 或 `new Function` 从字符串生成的代码也有效，而且在显示时优先于你给的名字：

```go
package main

import (
	"context"
	"errors"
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

	// A custom error class keeps its own name.
	_, err = vm.Eval(ctx, `class AppError extends Error {
  constructor(message) { super(message); this.name = 'AppError' }
}
throw new AppError('bad input')`)
	var e *beastjs.Error
	if errors.As(err, &e) {
		fmt.Println(e.Name, "-", e.Message)
	}

	// A comment names code that was generated or compiled from a string.
	_, err = vm.Eval(ctx, "throw new Error('x')\n//# sourceURL=generated/page.js")
	if errors.As(err, &e) {
		fmt.Print(e.Stack)
	}

	// An error the script caught can be read from Go as a Value.
	caught, err := vm.EvalValue(ctx, `(() => { try { null.x } catch (e) { return e } })()`)
	if err != nil {
		log.Fatal(err)
	}
	defer caught.Free()
	ce := beastjs.ErrorFromValue(caught)
	fmt.Println(ce.Name, "-", ce.Message)

	// An error from a Go function becomes a JavaScript error.
	vm.SetGlobal("fail", func() error { return errors.New("db is down") })
	_, err = vm.Eval(ctx, `fail()`)
	fmt.Println(err)

	// Return an *Error to choose the JavaScript class.
	vm.SetGlobal("tooBig", func() error {
		return &beastjs.Error{Name: "RangeError", Message: "value is too big"}
	})
	ok, _ := vm.Eval(ctx, `try { tooBig() } catch (e) { e instanceof RangeError }`)
	fmt.Println(ok)
}
```
```text
AppError - bad input
    at <eval> (generated/page.js:1:16)
TypeError - cannot read property 'x' of null
TypeError: db is down
true
```

行号仍然是引擎编译的那份源码的行号。`new Function(...)` 的函数体从第 3 行开始，和 V8 一样。

## 从 Go 抛出错误 {#throw-errors-from-go}

- 返回 `error` 的 Go 函数会抛出 `TypeError`，内容是这个 error 的文字，如上面的 `TypeError: db is down`。
- 想选种类，就返回 `*beastjs.Error`，把 `Name` 设成 `Error`、`TypeError`、`RangeError`、`SyntaxError`、`ReferenceError` 或 `InternalError`。脚本看到的就是那个类的实例。其他名字会作为 `Error` 抛出。
- 这些带类型的错误，信息最长 255 字节，超出会被截断。

## 读取脚本已经捕获的错误 {#read-an-error-a-script-caught}

捕获了异常的脚本不会返回 `error`。如果脚本把异常交给 Go，作为返回值或者 Go 函数的参数，就用 `beastjs.ErrorFromValue(v)` 读取。它借用 `v`，填上同样的字段。它会运行 JavaScript，比如 `message` 的 getter，所以受超时限制。

## 区分异常和被停止 {#tell-an-exception-from-a-stop}

超时、context 被取消和内存不足也会以 `*beastjs.Error` 的形式回来，但它们不是脚本造成的。先用 `errors.Is` 检查它们：见[超时和内存上限](timeouts-and-memory-limits.zh-CN.md#tell-what-ended-the-call)。被拒绝又一直没人处理的 promise 不是任何一次调用的错误：见 [Promise 和 async/await](promises-and-async.zh-CN.md#find-rejections-nobody-handled)。
