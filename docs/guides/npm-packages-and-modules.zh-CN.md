---
summary: '怎样在 beastjs 里运行 npm 包：用 esbuild、Vite 或 Rollup 像给浏览器那样打成一个文件，运行它，调用里面的函数，用 EvalModule 拆分代码，以及 VM 里没有而 npm 代码常要的全局变量'
description: '在 Go 里运行 npm 包：用 esbuild 打成一个文件，加载进 beastjs VM，调用函数，并解决缺少全局变量的报错。'
audience: app
order: 6
translatedFrom: 3c35a8323f65
read_when:
  - 要在 Go 里运行 npm 包，比如 Markdown 渲染器或校验库
  - 报错 require is not defined、process is not defined，或者 import 是语法错误
  - 打包文件加载时因为 console、setTimeout、MessageChannel 或别的全局变量报 ReferenceError
  - 想知道 ES 模块和 import 在 beastjs 里怎么用
---

# 在 Go 里运行 npm 包 {#run-npm-packages-in-go}

大多数 npm 包只要按浏览器需要的方式打包，就能在 beastjs 里原样运行。这个引擎不是 Node：没有 `require`，没有 `process`，没有 `fs`，也没有读文件的模块加载器。所以模块的事要在 Go 看到代码之前做完：**把包和它的依赖打成一个文件，然后运行这个文件。**

## 先打包，再运行 {#bundle-then-evaluate}

拿 [marked](https://github.com/markedjs/marked) 这个 Markdown 库来说。写一个很小的入口文件，把你想要的东西放到全局对象上：

```js
// entry.js
import { marked } from "marked";

globalThis.renderMarkdown = (text) => marked.parse(text);
```

用 esbuild 打包（Vite 和 Rollup 的做法一样）。平台选 browser，格式选 IIFE，也就是一个立刻运行的函数，除了你放到 `globalThis` 上的东西，什么都不留下：

```sh
pnpm add marked esbuild
pnpm exec esbuild entry.js --bundle --format=iife --platform=browser --minify --outfile=md.js
```

然后把这个文件嵌进你的 Go 程序，每个 VM 运行一次：

```go
package main

import (
	"context"
	_ "embed"
	"fmt"
	"log"

	"github.com/liustack/beastjs"
)

//go:embed md.js
var bundle string

func main() {
	vm, err := beastjs.NewVM(nil)
	if err != nil {
		log.Fatal(err)
	}
	defer vm.Close()
	ctx := context.Background()

	// Run the bundle once. It defines renderMarkdown on the global object.
	v, err := vm.EvalFileValue(ctx, "md.js", bundle)
	if err != nil {
		log.Fatal(err)
	}
	v.Free()

	html, err := vm.Call(ctx, "renderMarkdown", "# Hello\n\nSome *Go* and **JavaScript**.")
	fmt.Print(html)
	fmt.Println(err)
}
```
```text
<h1>Hello</h1>
<p>Some <em>Go</em> and <strong>JavaScript</strong>.</p>
<nil>
```

`EvalFileValue` 用一个名字运行脚本，所以错误和调用栈里写的是 `md.js`，它返回的 `Value` 要你释放。之后 `renderMarkdown` 就是这个 VM 的全局变量，用 `Call` 就能调用它。

打包文件在每个 VM 里都要运行一次，这需要时间。想在很多 VM 上运行它，就只编译一次：见[同时用很多个 VM](many-vms-and-pools.zh-CN.md#compile-once-share-the-bytecode)。

## 模块和 `import` {#modules-and-import}

打包文件不需要加载器，因为打包工具已经把文件拼在一起了。如果你想在 VM 里直接用 ES 模块，`EvalModule(ctx, name, js)` 用一个名字运行一个模块，之后运行的模块可以用这个名字 `import` 它。引擎从不读文件来找模块，所以要先运行每个依赖：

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

	// There is no module loader: run each dependency first, by the name
	// the importing module uses.
	if err := vm.EvalModule(ctx, "lib/math.mjs", `export const double = (n) => n * 2`); err != nil {
		log.Fatal(err)
	}
	err = vm.EvalModule(ctx, "main.mjs", `
import { double } from "lib/math.mjs"
globalThis.answer = double(21)
`)
	answer, _ := vm.Eval(ctx, `answer`)
	fmt.Println(answer, err)

	// A module that was never run cannot be imported.
	err = vm.EvalModule(ctx, "other.mjs", `import { x } from "./missing.mjs"`)
	fmt.Println(err)

	// Scripts have no import, require or process.
	for _, js := range []string{`import { double } from "lib/math.mjs"`, `require('fs')`, `process.env.NODE_ENV`} {
		_, err := vm.Eval(ctx, js)
		fmt.Println(err)
	}
}
```
```text
42 <nil>
ReferenceError: could not load module 'missing.mjs'
SyntaxError: expecting '('
ReferenceError: 'require' is not defined
ReferenceError: 'process' is not defined
```

- 相对路径按导入它的模块的名字解析：`lib/main.mjs` 导入 `./util.mjs`，得到名为 `lib/util.mjs` 的模块。从没运行过的模块会报错，就是上面的 `could not load module 'missing.mjs'`。
- `EvalModule` 只返回 error。模块想把结果交给 Go，就设置一个全局变量，或者调用你交给它的 Go 函数。
- `Eval` 运行的脚本里写 `import` 和 `export` 是语法错误。`import()` 在模块里可以用。
- 模块里的代码是严格模式。不是模块的脚本和 Node 有少数几处不同，见[严格模式和宽松模式](../reference/strict-and-sloppy.zh-CN.md)。

## 打包文件加载失败的时候 {#when-the-bundle-fails-to-load}

为浏览器或 Node 写的打包文件，会假定一些全局变量存在，而空白的 VM 没有它们。错误会点出第一个，比如 `ReferenceError: 'MessageChannel' is not defined`。缺的有这些：

| 全局变量 | 怎么办 |
| --- | --- |
| `process`，比如 `process.env.NODE_ENV` | 在构建时替换：`--define:process.env.NODE_ENV='"production"'` |
| `global` | 构建时加 `--define:global=globalThis` |
| `require`、`module`、`exports` | 按浏览器打包：打包工具会去掉它们 |
| `console` | 用 Go 函数加一个：见[在 JavaScript 里调用 Go 函数](calling-go-from-javascript.zh-CN.md#give-scripts-a-console) |
| `setTimeout`、`setInterval`、`queueMicrotask` | 见 [Promise 和 async/await](promises-and-async.zh-CN.md#when-a-script-wants-settimeout) |
| `atob`、`btoa`、`structuredClone`、`crypto`、`performance`、`AbortController`、`Event`、`MessageChannel`、`DOMException` | 给一个只做包用到的那部分事的替身，或者用 npm 上的 polyfill |
| `fetch`、`Request`、`Response`、`Headers` | 给一个用 `beastjs.Async` 做的 Go 函数（见 [Promise 和 async/await](promises-and-async.zh-CN.md#go-functions-that-wait)） |
| `window`、`document`、`navigator`、`localStorage` | 服务器上没有。用这个包的服务器版本，或者设上包要读的东西 |
| `Buffer`、`WebAssembly` | 没有 |

[内置了什么、没有什么](../reference/built-in.zh-CN.md)列出了 VM 的全部内容：`Intl`、`Temporal`、`URL`、`URLSearchParams`、`TextEncoder` 和 `TextDecoder` 都有，ES2023 的其余部分也有。

polyfill 和替身必须在需要它们的包之前运行，所以把它们放在最前面导入。在 ES 模块的打包文件里，导入按书写顺序运行：

```js
// polyfills.js
// Only streaming uses a MessageChannel, and renderToString does not stream.
globalThis.MessageChannel = class MessageChannel {
  constructor() {
    this.port1 = {};
    this.port2 = {};
  }
};
```

```js
// entry.js
import "./polyfills.js";
import { renderToString } from "react-dom/server";
```

[在 Go 里把 React 渲染成 HTML](render-react.zh-CN.md)就是这样加载 React 的服务端渲染器的。

## 检查你要发布的东西 {#check-what-you-ship}

发布之前先在 VM 里运行这个打包文件。缺少的全局变量会在代码第一次碰到它时才暴露，这可能比加载晚得多，所以用真实输入把你的程序会走到的代码路径都运行一遍。
