---
summary: 'beastjs 里 Go 类型和 JavaScript 值怎样互相转换，数字、字符串、结构体、map 和 BigInt 的细节，以及谁来释放 Value'
description: '了解 beastjs 里 Go 值和 JavaScript 值怎样互相转换，以及怎样在 Go 里保留 JavaScript 对象。'
audience: app
order: 1
translatedFrom: eb3842ee67f0
read_when:
  - 要把结构体、map、切片或数字传给 JavaScript，或者要读 JavaScript 返回的对象或数组
  - JavaScript 的数字回来是 float64，或者很大的整数丢了位数
  - 带 emoji、非法 UTF-8 或孤立代理项的字符串变成了 U+FFFD
  - 想在 Go 里保留 JavaScript 对象或函数，不知道谁该调用 Free
---

# 在 Go 和 JavaScript 之间传值 {#pass-values-between-go-and-javascript}

脚本和 Go 代码在两个地方交换值：`Eval` 和 `Call` 的结果，以及你给 `Call` 的参数和脚本调用的 Go 函数的参数。多数时候你用的是普通 Go 值，beastjs 替你转换。需要在 Go 里保留一个还活着的 JavaScript 对象时，用 `Value`。

## 从 JavaScript 到 Go {#from-javascript-to-go}

`Eval`、`Call`、`Value.Get` 和 `Value.Any` 把 JavaScript 值变成 Go 值：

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

	for _, js := range []string{
		`null`, `undefined`, `true`, `42`, `1.5`, `'héllo'`, `10n ** 20n`,
		`({a: 1})`, `[1, 2, 3]`, `new Date(0)`, `new Map([[1, 2]])`, `Symbol('x')`, `() => 1`,
	} {
		v, err := vm.Eval(context.Background(), js)
		fmt.Printf("%-18s %-20T %v %v\n", js, v, v, err)
	}
}
```
```text
null               <nil>                <nil> <nil>
undefined          beastjs.Undefined    undefined <nil>
true               bool                 true <nil>
42                 float64              42 <nil>
1.5                float64              1.5 <nil>
'héllo'            string               héllo <nil>
10n ** 20n         *big.Int             100000000000000000000 <nil>
({a: 1})           *beastjs.Object      {"a":1} <nil>
[1, 2, 3]          *beastjs.Object      [1,2,3] <nil>
new Date(0)        *beastjs.Object      "1970-01-01T00:00:00.000Z" <nil>
new Map([[1, 2]])  *beastjs.Object      {} <nil>
Symbol('x')        beastjs.Unsupported  unsupported javascript type <nil>
() => 1            *beastjs.Object      undefined <nil>
```

| JavaScript | Go |
| --- | --- |
| `null` | `nil` |
| `undefined` | `beastjs.Undefined{}` |
| 布尔值 | `bool` |
| 数字 | `float64`，不管是不是整数 |
| 字符串 | `string` |
| `BigInt` | `*big.Int` |
| 对象、数组、`Date` 等 | `*beastjs.Object` |
| symbol | `beastjs.Unsupported{}` |

要知道三件事：

- **每个数字都是 `float64`**，和 `encoding/json` 一样，所以 `32 / 2` 是 `float64(16)`，不是 `int`。需要整数就自己转，或者用 `Into` 读对象，它能填整数字段。
- **`*Object` 是副本，不是那个对象。** 它存的是 `JSON.stringify` 在转换那一刻为对象生成的 JSON。用 `Into(&v)`、`String()` 或 `MarshalJSON()` 读取。JSON 表达不了的内容会丢：`Map` 变成 `{}`，函数变成 `undefined`。想保留函数或还活着的对象，用 `EvalValue`（见[在 Go 里保留 JavaScript 值](#keep-a-javascript-value-in-go)）。
- **有循环引用的对象会报错**：`circular reference`，和 `JSON.stringify` 一样。

## 从 Go 到 JavaScript {#from-go-to-javascript}

`Call` 的参数和你交给 `SetGlobal` 的值，按它们的 Go 类型变成 JavaScript 值：

```go
package main

import (
	"context"
	"fmt"
	"log"
	"math/big"

	"github.com/liustack/beastjs"
)

type User struct {
	Name string   `json:"name"`
	Age  int      `json:"age"`
	Tags []string `json:"tags"`
}

func main() {
	vm, err := beastjs.NewVM(nil)
	if err != nil {
		log.Fatal(err)
	}
	defer vm.Close()
	ctx := context.Background()

	_, err = vm.Eval(ctx, `function describe(x) {
  return typeof x + ' ' + (typeof x === 'bigint' ? String(x) : JSON.stringify(x))
}`)
	if err != nil {
		log.Fatal(err)
	}

	for _, arg := range []any{
		nil, true, 7, 2.5, "text", big.NewInt(1 << 40),
		[]int{1, 2}, map[string]int{"a": 1},
		User{"Ann", 30, []string{"go"}}, []byte("hi"), beastjs.Undefined{},
	} {
		out, err := vm.Call(ctx, "describe", arg)
		fmt.Printf("%-18T %v %v\n", arg, out, err)
	}

	// A Go value can also be put on the global object as it is.
	if err := vm.SetGlobal("user", User{"Bo", 5, nil}); err != nil {
		log.Fatal(err)
	}
	out, _ := vm.Eval(ctx, `user.name + ' is ' + user.age`)
	fmt.Println(out)
}
```
```text
<nil>              object null <nil>
bool               boolean true <nil>
int                number 7 <nil>
float64            number 2.5 <nil>
string             string "text" <nil>
*big.Int           bigint 1099511627776 <nil>
[]int              object [1,2] <nil>
map[string]int     object {"a":1} <nil>
main.User          object {"name":"Ann","age":30,"tags":["go"]} <nil>
[]uint8            string "aGk=" <nil>
beastjs.Undefined  undefined undefined <nil>
Bo is 5
```

| Go | JavaScript |
| --- | --- |
| `nil` | `null` |
| `beastjs.Undefined{}` | `undefined` |
| `bool` | 布尔值 |
| `int`、`int64`、`uint`、`float64` 和其他数字类型 | 数字 |
| `string` | 字符串 |
| `*big.Int` | `BigInt`（`nil` 是 `null`） |
| `beastjs.Value` | 原样的那个值 |
| `*beastjs.Builtin`、`func(beastjs.Args) (beastjs.Value, error)`、`beastjs.Async(f)` | 函数（见[在 JavaScript 里调用 Go 函数](calling-go-from-javascript.zh-CN.md)） |
| 其他一切：结构体、map、切片、`[]byte`、`float32` | `encoding/json` 对它的处理结果 |

最后一行走的是 `encoding/json`，所以 `json:"name"` 这样的结构体标签有效，结构体里的 nil 切片是 `null`，`[]byte` 变成 base64 字符串（上面的 `"aGk="`）。`error` 没有导出字段，会变成 `{}`：改传 `err.Error()`。

大于 2^53 的整数作为 JavaScript 数字会丢精度。把它作为 `*big.Int` 传过去得到 `BigInt`，或者作为字符串传。

## 字符串和 UTF-8 {#strings-and-utf-8}

Go 字符串是 UTF-8，JavaScript 字符串是 16 位单元的序列，所以长度不同，也有少数字符串不能原样通过：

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

	// JavaScript counts UTF-16 units, Go counts bytes.
	if err := vm.SetGlobal("goLen", func(s string) int { return len(s) }); err != nil {
		log.Fatal(err)
	}
	n, _ := vm.Eval(ctx, `goLen('😀') + ' bytes in Go, ' + '😀'.length + ' units in JavaScript'`)
	fmt.Println(n)

	// A lone surrogate is not valid UTF-8, so Go gets U+FFFD.
	s, _ := vm.Eval(ctx, `'a\ud800b'`)
	fmt.Printf("%q\n", s)

	// Invalid UTF-8 from Go reads as U+FFFD, one for each bad byte.
	got, _ := vm.Call(ctx, "String", "bad\xffbyte")
	fmt.Printf("%q\n", got)
}
```
```text
4 bytes in Go, 2 units in JavaScript
"a�b"
"bad�byte"
```

- 含非法 UTF-8 的 Go 字符串到 JavaScript 时，每个坏字节变成一个 `U+FFFD`。
- 含孤立代理项（比如半个 emoji）的 JavaScript 字符串到 Go 时，那个位置变成 `U+FFFD`。成对的代理项是一个字符，完整通过。
- 必须原样保留孤立代理项的 Go 函数，用 `Args.UTF16` 或 `Args.WTF8` 读参数，不用 `Args.String`。

## 在 Go 里保留 JavaScript 值 {#keep-a-javascript-value-in-go}

有时副本不够用：你想调用脚本做出来的函数，想保留一个回调，或者想读一个还活着的对象的属性。`EvalValue`、`CallValue`、`GetValue`、`NewObject`、`GlobalObject` 以及其他名字以 `Value` 结尾、或者用来创建值的方法，会给你一个 `beastjs.Value`：它是对 VM 里某个 JavaScript 值的引用。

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

	// A method that ends in Value hands you a Value. It is yours to Free.
	cart, err := vm.EvalValue(ctx, `({count: 3, items: ['tea', 'milk'], total() { return this.count * 2 }})`)
	if err != nil {
		log.Fatal(err)
	}
	defer cart.Free()

	count, _ := cart.Get("count")
	fmt.Println(count)

	if err := cart.Set("count", 5); err != nil {
		log.Fatal(err)
	}

	// Get a method as a Value and call it with the object as this.
	totalFn, _ := cart.GetValue("total")
	defer totalFn.Free()
	out, err := totalFn.Call(ctx, cart)
	fmt.Println(out, err)

	// JavaScript hands Go a callback, and Go keeps a Dup to call it later.
	var callbacks []beastjs.Value
	err = vm.SetGlobal("onEvent", func(a beastjs.Args) (beastjs.Value, error) {
		callbacks = append(callbacks, a.Value(0).Dup())
		return beastjs.Value{}, nil
	})
	if err != nil {
		log.Fatal(err)
	}
	if _, err := vm.Eval(ctx, `onEvent((name) => 'hello ' + name)`); err != nil {
		log.Fatal(err)
	}
	for _, cb := range callbacks {
		out, err := cb.Call(ctx, beastjs.Value{}, "gopher")
		fmt.Println(out, err)
		cb.Free()
	}
}
```
```text
3
10 <nil>
hello gopher <nil>
```

`Value` 只有一条所有权规则：**所有权只随返回值转移。**

- 方法返回给你的 `Value` 归你。用完调用一次 `Free`，通常配合 `defer`。`Free` 会把变量变成零值 `Value`，所以释放两次、或者在出错的路径上释放都是安全的。
- 你传给方法的 `Value` 只是借用。方法不会释放它，它仍然归你。
- JavaScript 交给你的 Go 函数的 `Value` 也是借用，只在函数返回前有效。想保留更久，就保留它的 `Dup`，像上面的回调那样，用完再释放这个 `Dup`。
- 你的 Go 函数返回的 `Value` 交给 JavaScript。返回参数的 `Dup`，不要直接返回参数本身。
- 用赋值做出的拷贝不是新的引用。两个 goroutine 各自释放同一个变量，就释放了两次，所以给其中一个传 `Dup`。
- `Close` 会释放 VM 里剩下的所有 `Value`，所以一个和 VM 同寿命的 `Value` 不需要 `Free`。`Close` 之后不要再用任何 `Value`。

零值 `Value{}` 是 `undefined`。它不属于任何 VM，所以任何 VM 都接受它，释放它什么也不做。

`Value.Get(name)` 和 `Value.Set(name, x)` 像 JavaScript 那样读写属性，getter、setter 和 proxy 都会运行。写入失败（比如写冻结的对象）是 `TypeError`。`Value.Call(ctx, this, args...)` 调用一个函数值，`this` 由你给（不要 `this` 就传零值 `Value`）。
