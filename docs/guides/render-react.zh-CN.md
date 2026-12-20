---
summary: '怎样用 beastjs 在 Go 程序里把 React 组件渲染成 HTML 字符串：打包 react-dom/server，它需要的全局变量，从 Go 调用渲染函数，beastjs/tifa 包多了什么，以及完整框架 Tifa 适合用在哪里'
description: '用 beastjs 在 Go 里把 React 渲染成 HTML，不需要 Node：打包 react-dom/server，调用 renderToString。'
audience: app
order: 9
translatedFrom: eac1cd682731
read_when:
  - 要在 Go 程序里做 React 服务端渲染，旁边不放 Node 服务
  - react-dom/server 加载时因为 TextEncoder 或 MessageChannel 报 ReferenceError
  - 想知道 beastjs/tifa 包和 __tifa_ 函数是做什么的
  - 要在自己用 beastjs 渲染 React 和使用 Tifa 框架之间做选择
---

# 在 Go 里把 React 渲染成 HTML {#render-react-to-html-in-go}

Go 服务器可以在自己的进程里把 React 页面渲染成 HTML，旁边不需要 Node 服务。beastjs 就是为此做的：它是 [Tifa](https://tifago.com) 底下的引擎，Tifa 是渲染 React 页面的 Go 框架。本文先讲只用 React 和 beastjs 的朴素做法，再说 `beastjs/tifa` 包是什么，以及什么时候该用框架。

## 渲染一个组件 {#render-a-component}

把你的 React 代码连同 `react-dom/server`，像为浏览器打包那样打成一个文件（见[在 Go 里运行 npm 包](npm-packages-and-modules.zh-CN.md)）。Go 在每个 VM 里运行这个文件一次，然后每个页面调用一次渲染函数。

**1. React 这一边。** `react-dom/server` 加载时会找 `TextEncoder`、`TextDecoder` 和 `MessageChannel`，VM 里这三样都没有。`renderToString` 不做流式输出，所以 `MessageChannel` 用一个空的替身就行，但 `TextEncoder` 要干真活，需要一个真正的 polyfill：

```js
// polyfills.js
import { TextEncoder, TextDecoder } from "@kayahr/text-encoding/no-encodings";

globalThis.TextEncoder = TextEncoder;
globalThis.TextDecoder = TextDecoder;
// Only streaming uses a MessageChannel, and renderToString does not stream.
globalThis.MessageChannel = class MessageChannel {
  constructor() {
    this.port1 = {};
    this.port2 = {};
  }
};
```

```jsx
// page.jsx
import "./polyfills.js"; // first: the imports run in this order
import { createElement as h } from "react";
import { renderToString } from "react-dom/server";

function Greeting({ name, items }) {
  return h(
    "main",
    { className: "page" },
    h("h1", null, "Hello, ", name, "!"),
    h("ul", null, items.map((item) => h("li", { key: item }, item))),
  );
}

globalThis.render = (props) => renderToString(h(Greeting, props));
```

```sh
pnpm add react react-dom @kayahr/text-encoding esbuild
pnpm exec esbuild page.jsx --bundle --format=iife --platform=browser --minify \
  --define:process.env.NODE_ENV='"production"' --outfile=page.js
```

把 `NODE_ENV` 设成 `"production"`，得到的是 React 更小更快的生产版本。

**2. Go 这一边。** 嵌入打包文件，运行它，然后用页面的数据调用 `render`：

```go
package main

import (
	"context"
	_ "embed"
	"fmt"
	"log"

	"github.com/liustack/beastjs"
	"github.com/liustack/beastjs/tifa"
)

//go:embed page.js
var bundle string

func main() {
	vm, err := beastjs.NewVM(nil)
	if err != nil {
		log.Fatal(err)
	}
	defer vm.Close()

	// Defines the __tifa_* functions that a bundle built for tifa calls.
	// A plain bundle like this one does not use them, so this line is optional.
	if err := tifa.Register(vm); err != nil {
		log.Fatal(err)
	}

	ctx := context.Background()
	v, err := vm.EvalFileValue(ctx, "page.js", bundle)
	if err != nil {
		log.Fatal(err)
	}
	v.Free()

	// Data goes in as arguments, and the HTML comes out as a string.
	props := map[string]any{"name": "Ada", "items": []string{"Go", "<JS>"}}
	html, err := vm.Call(ctx, "render", props)
	fmt.Println(html)
	fmt.Println(err)

	fmt.Println(tifa.Hooks())
}
```
```text
<main class="page"><h1>Hello, <!-- -->Ada<!-- -->!</h1><ul><li>Go</li><li>&lt;JS&gt;</li></ul></main>
<nil>
[__tifa_random_bytes__ __tifa_murmur2__ __tifa_escape __tifa_copy_props __tifa_start_tag __tifa_end_tag __tifa_async_context__]
```

数据作为参数传进去，转换方式见[在 Go 和 JavaScript 之间传值](passing-values.zh-CN.md)，HTML 以字符串的形式出来。渲染本身不做任何网络或文件操作：页面需要的东西先在 Go 里加载好，再传进去。文本由 React 转义：`<JS>` 出来是 `&lt;JS&gt;`。

用 [VM 池](many-vms-and-pools.zh-CN.md)同时渲染很多页面，并给每次渲染一个带截止时间的 context（见[超时和内存上限](timeouts-and-memory-limits.zh-CN.md)）。任何一次渲染失败之后，关掉那个 VM，换一个新的。

## `beastjs/tifa` 多了什么 {#what-beastjstifa-adds}

`github.com/liustack/beastjs/tifa` 在 VM 上定义几个全局函数，名字都是 `__tifa_*`。每个都用 C 写在引擎里面，各自替 React 或 emotion 样式库里一个每个页面都要反复调用的函数干活：

| 函数 | 替哪个函数干活 |
| --- | --- |
| `__tifa_escape(text)` | React DOM 的 `escapeTextForBrowser`：把文本转义成 HTML |
| `__tifa_start_tag(...)`、`__tifa_end_tag(tag)` | React DOM 里写元素开始标签（带属性和样式）和结束标签的函数 |
| `__tifa_copy_props(...)` | `createElement` 和 `cloneElement` 里复制 props 的循环 |
| `__tifa_murmur2__(s)` | `@emotion/hash` 的字符串哈希 |
| `__tifa_random_bytes__(n)` | 来自 Go 的 `n` 个随机字节，base64 形式，打包文件的 `crypto.getRandomValues` 读它 |
| `__tifa_async_context__` | 一个让异步上下文穿过 promise 的对象，给 `AsyncLocalStorage` 用 |

`tifa.Register(vm)` 在打包文件运行之前、在一个新 VM 上定义全部这些函数，只做一次。`tifa.RegisterHook(vm, name)` 只定义其中一个，`tifa.Hooks()` 列出所有名字。

定义它们本身不会改变任何东西。只有打包文件的代码去要它们，它们才会被用到，而按上面做出来的打包文件从不去要：有没有它们，运行结果都一样。Tifa 框架的打包文件会去要，因为 Tifa 的构建把其中 React DOM 的一部分改写成调用这些函数。

这个包是为 Tifa 服务的。它的名字和作用跟着 Tifa 构建的打包文件走，也随之变化，不对其他程序作任何承诺。把它当成一个可选的加速手段，只给专门为用它而构建的打包文件，别的事不要依赖它。

## 什么时候改用 Tifa {#when-to-use-tifa-instead}

渲染一个组件只是提供页面这件事里很小的一部分。其余的是路由、渲染前加载数据、缓存、后台任务、开发服务器和构建。[Tifa](https://tifago.com) 是建在 beastjs 之上、把这些全做了的 Go 框架：Go 加载数据、处理请求，React 在 VM 池里把页面渲染成完整的 HTML，浏览器里再由 TanStack Router 接手。它作为一个进程运行，运行时不需要 Node。只想在已有的 Go 程序里把组件变成 HTML 时，单独用 beastjs。
