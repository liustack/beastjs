---
summary: '怎样让脚本调用 Go：用 SetGlobal 交出普通 Go 函数，更快的 Builtin 写法，参数、结果、错误和 panic 怎样跨过去，以及怎样给脚本一个 console'
description: '让 JavaScript 调用 Go 函数：用 SetGlobal 交出函数，返回值和错误，写更快的 Builtin，以及添加 console。'
audience: app
order: 2
translatedFrom: 50d34b905d5d
read_when:
  - 想让 JavaScript 调用 Go 函数，比如查数据库、写日志或某个辅助函数
  - 脚本收到 TypeError，信息是 cannot convert argument、not enough arguments 或 cannot assign
  - 要把 error 或结构体从 Go 函数返回给 JavaScript
  - 脚本需要 console，而 console.log 没有定义
---

# 在 JavaScript 里调用 Go 函数 {#call-go-functions-from-javascript}

VM 里没有文件、没有网络，也没有 `console`：脚本只能碰到你交给它的东西。把 Go 函数交给脚本的办法是 `VM.SetGlobal(name, v)`。它在全局对象上放一个属性，之后这个 VM 里的每个脚本都能按名字调用它。

## 普通的 Go 函数 {#an-ordinary-go-function}

把任何 Go 函数交给 `SetGlobal`。beastjs 把每个参数转成对应形参的类型，再把结果转回来：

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

type Point struct{ X, Y int }

func main() {
	vm, err := beastjs.NewVM(nil)
	if err != nil {
		log.Fatal(err)
	}
	defer vm.Close()

	must := func(err error) {
		if err != nil {
			log.Fatal(err)
		}
	}
	must(vm.SetGlobal("upper", strings.ToUpper))
	must(vm.SetGlobal("div", func(a, b int) (int, error) {
		if b == 0 {
			return 0, errors.New("division by zero")
		}
		return a / b, nil
	}))
	must(vm.SetGlobal("pair", func() (string, int) { return "a", 1 }))
	must(vm.SetGlobal("origin", func() Point { return Point{1, 2} }))
	must(vm.SetGlobal("norm", func(p Point) int { return p.X*p.X + p.Y*p.Y }))
	must(vm.SetGlobal("show", func(a ...int) { fmt.Println("show:", a) }))
	must(vm.SetGlobal("appName", "demo"))

	for _, js := range []string{
		`upper('go')`,
		`div(7, 2)`,
		`try { div(1, 0) } catch (e) { e.name + ': ' + e.message }`,
		`pair()`,
		`origin()`,
		`norm({X: 3, Y: 4})`,
		`show(1, 2, 3)`,
		`appName`,
		`try { div(1.5, 2) } catch (e) { e.message }`,
		`try { div(1) } catch (e) { e.message }`,
		`try { upper(1) } catch (e) { e.message }`,
	} {
		v, err := vm.Eval(context.Background(), js)
		fmt.Printf("%-58s => %v %v\n", js, v, err)
	}
}
```
```text
upper('go')                                                => GO <nil>
div(7, 2)                                                  => 3 <nil>
try { div(1, 0) } catch (e) { e.name + ': ' + e.message }  => TypeError: division by zero <nil>
pair()                                                     => ["a",1] <nil>
origin()                                                   => {"X":1,"Y":2} <nil>
norm({X: 3, Y: 4})                                         => 25 <nil>
show: [1 2 3]
show(1, 2, 3)                                              => undefined <nil>
appName                                                    => demo <nil>
try { div(1.5, 2) } catch (e) { e.message }                => calling div: cannot convert argument 1, 1.5, to int <nil>
try { div(1) } catch (e) { e.message }                     => not enough arguments in call to div <nil>
try { upper(1) } catch (e) { e.message }                   => calling upper: cannot assign float64 to string <nil>
```

规则如下：

- **结果。** 没有结果是 `undefined`。一个结果就是那个值。几个结果是一个数组。最后一个结果的类型是 `error` 且不为 nil 时会被抛出，其他结果丢掉。结构体变成对象，写法和 `encoding/json` 一样（见[在 Go 和 JavaScript 之间传值](passing-values.zh-CN.md)）。
- **参数。** 数字只有在是整数、并且在该类型范围内时才能传给整数形参，所以 `div(1.5, 2)` 是 `TypeError`。类型为 `any` 的形参得到 `float64`。对象或数组传给结构体、map、切片、数组形参，或者指向它们的指针形参时，按 `encoding/json` 的读法填进去，所以 `norm` 把 `{X: 3, Y: 4}` 收成一个 `Point`，放不进去的值是 `TypeError`。类型为 `*beastjs.Object` 或 `any` 的形参收到的是 `*Object`，用 `Into` 读取。可变参数形参接收剩下的所有参数。
- **调用错了就抛错。** 参数太少、太多，或者某个参数放不进去，都会抛出一个点名这个 Go 函数的 `TypeError`。脚本可以捕获它。
- **返回的 error 在脚本里是 `TypeError`**，内容是这个 error 的文字。
- **不是函数呢？** `SetGlobal("appName", "demo")` 会把任何其他 Go 值放到全局对象上，转换方式和 `Call` 的参数一样。

`SetGlobal` 会替换同名的属性，`Array` 这样的内建对象也一样。不能重新定义的名字，比如 `undefined` 或脚本顶层的 `var`，会返回错误。

## 更快的函数：`func(Args) (Value, error)` {#a-fast-function-funcargs-value-error}

普通 Go 函数用反射转换参数和结果。对脚本要调用成千上万次的函数，比如表格每一行调一次，就写成直接从 `Args` 读参数、返回 `Value` 的函数。这样什么都不转换，也不用反射：

```go
package main

import (
	"context"
	"fmt"
	"log"

	"github.com/liustack/beastjs"
)

// A Builtin is made once for the whole process, so give it no state of its own.
var add = beastjs.NewBuiltin("add", 2, func(a beastjs.Args) (beastjs.Value, error) {
	x, ok1 := a.Number(0)
	y, ok2 := a.Number(1)
	if !ok1 || !ok2 {
		return beastjs.Value{}, &beastjs.Error{Name: "TypeError", Message: "add needs two numbers"}
	}
	return a.VM().NewFloat64(x + y), nil
})

func main() {
	vm, err := beastjs.NewVM(nil)
	if err != nil {
		log.Fatal(err)
	}
	defer vm.Close()

	if err := vm.SetGlobal("add", add); err != nil {
		log.Fatal(err)
	}

	// A function made for one VM may close over that VM's own state.
	calls := 0
	err = vm.SetGlobal("count", func(a beastjs.Args) (beastjs.Value, error) {
		calls++
		return a.VM().NewInt(calls), nil
	})
	if err != nil {
		log.Fatal(err)
	}

	for _, js := range []string{
		`add(2, 3)`,
		`try { add('x', 1) } catch (e) { e.name + ': ' + e.message }`,
		`count() + count() + count()`,
		`add.name + ' ' + add.length`,
	} {
		v, err := vm.Eval(context.Background(), js)
		fmt.Printf("%-62s => %v %v\n", js, v, err)
	}
}
```
```text
add(2, 3)                                                      => 5 <nil>
try { add('x', 1) } catch (e) { e.name + ': ' + e.message }    => TypeError: add needs two numbers <nil>
count() + count() + count()                                    => 6 <nil>
add.name + ' ' + add.length                                    => add 2 <nil>
```

- `Args` 有 `Len`、`Number`、`String`、`Bool`、`Value`、`This` 和 `VM`。`Number`、`String` 和 `Bool` 只在类型相符时给出值，其他情况 `ok` 为 false。它们不做任何转换。
- `Args.StringLen(i)` 不复制字符串就读出它的长度，所以函数可以先拒绝过长的字符串。`Latin1` 和 `UTF16` 不复制，直接给出引擎自己存的字符，适合要扫描很多短字符串的函数。
- 你返回的 `Value` 交给 JavaScript。返回 `beastjs.Value{}` 表示 `undefined`。不是你自己做出来的 `Value`，比如参数，必须返回它的 `Dup`。
- 你返回的 `*beastjs.Error` 会按它的 `Name` 抛出对应的类型：`Error`、`TypeError`、`RangeError`、`SyntaxError`、`ReferenceError` 或 `InternalError`。其他 error 抛成 `TypeError`。
- `Args.This()` 是 `this`：函数单独调用时是 undefined，作为方法调用时是那个对象。

这样的函数可以直接交给 `SetGlobal`，像上面的 `count` 那样，并在闭包里用这一个 VM 自己的状态。也可以用 `NewBuiltin(name, length, fn)` 做一个 `*beastjs.Builtin`，只做一次，放在包级变量里，再交给每个 VM。`Builtin` 被所有 goroutine 上的所有 VM 共用，所以它必须能并发使用，一个进程最多容纳 32768 个。`Builtin` 在脚本看来像 `Math.max` 这样的内建函数：有名字和长度，没有 `prototype`，也不能用 `new` 调用。

在 Apple M4 上，把两个数相加的调用，用 `Builtin` 大约 30 ns，用普通的 `func(x, y int) int` 大约 165 ns。

## Go 函数 panic 的时候 {#when-the-go-function-panics}

Go 函数里的 panic 不会变成 JavaScript 异常。它穿过脚本一路向上，路上不会运行任何 `catch` 或 `finally`，最后从启动脚本的那个 `Eval` 或 `Call` 里冒出来。你可以在那里 `recover`，之后 VM 仍然能用。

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

	if err := vm.SetGlobal("boom", func() { panic("kaboom") }); err != nil {
		log.Fatal(err)
	}

	func() {
		defer func() { fmt.Println("recovered in Go:", recover()) }()
		// The script's catch and finally do not run: the panic goes straight
		// through the script to the Go code that called Eval.
		vm.Eval(context.Background(), `try { boom() } catch (e) { globalThis.sawIt = true }`)
	}()

	v, err := vm.Eval(context.Background(), `typeof sawIt + ', and the VM still works: ' + (1 + 1)`)
	fmt.Println(v, err)
}
```
```text
recovered in Go: kaboom
undefined, and the VM still works: 2 <nil>
```

## Go 函数阻塞的时候 {#when-the-go-function-blocks}

等待的 Go 函数，比如等数据库或 HTTP 请求，会占住脚本和 goroutine 直到返回，超时不会把它打断：函数返回后，脚本在下一步停下。需要等待的工作，给 `SetGlobal` 一个用 `beastjs.Async` 做的函数，它给脚本返回一个 promise（见 [Promise 和 async/await](promises-and-async.zh-CN.md)）。

## 给脚本一个 console {#give-scripts-a-console}

新 VM 没有 `console`，调用 `console.warn` 的库会以 `ReferenceError` 失败。用 Go 函数做一个。`Value.Set` 像属性赋值一样把函数放到对象上：

```go
package main

import (
	"context"
	"fmt"
	"log"
	"strings"

	"github.com/liustack/beastjs"
)

// installConsole gives the VM a console whose methods print to stdout.
func installConsole(vm *beastjs.VM) error {
	global := vm.GlobalObject()
	defer global.Free()
	console, err := vm.NewObject()
	if err != nil {
		return err
	}
	defer console.Free()

	for _, level := range []string{"log", "info", "warn", "error"} {
		err := console.Set(level, func(a beastjs.Args) (beastjs.Value, error) {
			parts := make([]string, a.Len())
			for i := range parts {
				if s, ok := a.String(i); ok {
					parts[i] = s
					continue
				}
				v := a.Value(i) // borrowed: no Free
				j, err := v.MarshalJSON()
				if err != nil {
					return beastjs.Value{}, err
				}
				parts[i] = string(j)
			}
			fmt.Printf("[js %s] %s\n", level, strings.Join(parts, " "))
			return beastjs.Value{}, nil
		})
		if err != nil {
			return err
		}
	}
	return global.Set("console", console)
}

func main() {
	vm, err := beastjs.NewVM(nil)
	if err != nil {
		log.Fatal(err)
	}
	defer vm.Close()
	if err := installConsole(vm); err != nil {
		log.Fatal(err)
	}
	_, err = vm.Eval(context.Background(), `console.log('hello', {a: 1}, [1, 2]); console.warn('careful')`)
	fmt.Println(err)
}
```
```text
[js log] hello {"a":1} [1,2]
[js warn] careful
<nil>
```

上面的函数把字符串原样读出来，其他内容写成 JSON。如果你有自己的日志器，就把这些行发给它，不用 `fmt`。
