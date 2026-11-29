---
title: 使用 beastjs
audience: user
order: 1
translatedFrom: d54ecd3290a3
---

# 使用 beastjs

[English](index.md) · 简体中文

给用 `github.com/liustack/beastjs` 在 Go 程序里跑 JavaScript 的 Go 开发者，也给用 `beastjs` 命令跑脚本的人。

- [Eval 和 Call 之外的 Go API](api.zh-CN.md)：找到从 JavaScript 调用 Go、结束一次调用、压低 VM 内存、设置 VM 时钟和加快 React 渲染要用的函数，每个都写了是哪个版本加入的。
- [beastjs 命令](command.zh-CN.md)：不写 Go，也能在引擎上跑脚本，或者用脚本复现引擎的问题。
- [JavaScript 引擎对比](benchmarks.zh-CN.md)：看引擎渲染页面的速度和 V8 测试套件的分数，和其他 Go 引擎以及三个原生解释器相比如何，以及怎样自己重跑这个对比。
- [从 modernc.org/quickjs 迁移](from-modernc.zh-CN.md)：弄清代码和 `go.mod` 要改什么，哪些行为不一样。

## 严格代码和宽松代码

引擎是为严格代码和 ES 模块做的，也按它们测。tifa 的 bundle 是模块，里面的代码全是严格的，打进去的 CommonJS 包也一样。宽松代码也能跑，行为和 QuickJS 一样。崩溃、内存错误、上限不生效，以及真实的库或 bundle 会碰到的错误结果，在宽松代码里和严格代码里一样会修。

QuickJS 只在宽松代码里和标准不一致的地方（`with`、宽松的直接 `eval`、Annex B 的旧规则），引擎保持 QuickJS 的做法，除非真实代码会碰到。已知的几处，Node 都按标准来：

- `with` 的对象自带 `eval` 属性时，`eval(...)` 拿到的 `this` 不是这个对象。
- `(function f() { var f = 6; eval(""); return f })()` 返回函数本身，Node 返回 6。
- 在 `with` 块里声明的 `const`，在声明之前被写时抛 TypeError，Node 抛 ReferenceError。
- 严格代码写宽松函数表达式自己的名字，隔着 `with`，或那个函数调了宽松的直接 `eval` 时，不抛错，Node 抛 TypeError。
- 宽松代码里，类的计算键和 `extends` 表达式按宽松代码运行：写入失败时不报错，写未声明的名字会建出全局变量，Node 会抛 TypeError 或 ReferenceError。

`new Function` 和间接 `eval` 生成的代码，除非开头写了 `"use strict"`，都是宽松的，哪怕是模块生成的也一样。EJS、lodash 的 `_.template` 这类模板引擎生成的就是带 `with` 的这种代码，它们的行为和在 QuickJS 里一样。
