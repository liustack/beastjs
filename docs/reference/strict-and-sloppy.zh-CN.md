---
summary: '宽松代码在哪些地方和 Node 运行结果不同（with、直接 eval、Annex B、类的键和 extends），以及为什么引擎是为严格代码和模块做的、也按它们测'
description: '了解 beastjs 里宽松代码和 Node 不一样的地方，比如 with 和直接 eval，以及为什么严格代码和模块才是受支持的用法。'
audience: app
order: 3
translatedFrom: f73749316bec
read_when:
  - 不是模块的脚本在 with、直接 eval 或 Annex B 附近和 Node 表现不同
  - 运行 EJS、lodash 的 _.template 这类会生成带 with 的代码的模板引擎
  - 报告只在宽松代码里才出现的、和标准不一致的地方
---

# beastjs 里的严格模式和宽松模式 {#strict-mode-and-sloppy-mode-in-beastjs}

引擎是为严格代码和 ES 模块做的，也按它们测。tifa 的 bundle 是模块，里面的代码全是严格的，打进去的 CommonJS 包也一样。宽松代码也能跑，行为和 QuickJS 一样。崩溃、内存错误、上限不生效，以及真实的库或 bundle 会碰到的错误结果，在宽松代码里和严格代码里一样会修。

QuickJS 只在宽松代码里和标准不一致的地方（`with`、宽松的直接 `eval`、Annex B 的旧规则），引擎保持 QuickJS 的做法，除非真实代码会碰到。已知的几处，Node 都按标准来：

- `with` 的对象自带 `eval` 属性时，`eval(...)` 拿到的 `this` 不是这个对象。
- `(function f() { var f = 6; eval(""); return f })()` 返回函数本身，Node 返回 6。
- 在 `with` 块里声明的 `const`，在声明之前被写时抛 TypeError，Node 抛 ReferenceError。
- 严格代码写宽松函数表达式自己的名字，隔着 `with`，或那个函数调了宽松的直接 `eval` 时，不抛错，Node 抛 TypeError。
- 宽松代码里，类的计算键和 `extends` 表达式按宽松代码运行：写入失败时不报错，写未声明的名字会建出全局变量，Node 会抛 TypeError 或 ReferenceError。

`new Function` 和间接 `eval` 生成的代码，除非开头写了 `"use strict"`，都是宽松的，哪怕是模块生成的也一样。EJS、lodash 的 `_.template` 这类模板引擎生成的就是带 `with` 的这种代码，它们的行为和在 QuickJS 里一样。
