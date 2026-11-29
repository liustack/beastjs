// Copyright (c) 2026 The liustack/beastjs Authors.
// SPDX-License-Identifier: MIT
// Use of this source code is governed by the MIT license in LICENSE at the
// root of this repository.
const out = [], print = (...a) => out.push(a.join(" "))
// An arrow function whose one parameter, with no parentheses, is named async
// (async => async) is a plain arrow function, wherever an expression can be:
// a statement, a default value, an object, an argument, a for head, a class
// field. "async" then a line break before the "=>", or before the name of an
// async arrow function, is a SyntaxError. Each line is what Node 24 prints.
function t(name, src) {
  let r;
  try { r = (0, eval)(src); r = typeof r === "function" ? "function" : JSON.stringify(r); } catch (e) { r = e.name; }
  print(name, r);
}
t("statement", "var f = async => async + 1; f(1)");
t("parentheses", "((async) => async + 2)(1)");
t("default value", "((a = async => async) => a(3))()");
t("object value", "({ k: async => async * 2 }).k(4)");
t("argument", "[1].map(async => async + 5)[0]");
t("for head", "for (var f = async => async; false;) ; f(6)");
t("class field", "new (class { f = async => async })().f(7)");
t("after yield", "(function* () { yield async => async; })().next().value(8)");
t("body block", "(async => { return async; })(9)");
t("await name", "var await = 10; (async => await)(1)");
t("regexp in default", "((a = async => /x/.test('x')) => a())()");
t("divide", "(async => async / 2 / 1)(22)");
t("two names", "((async, b) => async + b)(1, 2)");
t("pattern", "(([async]) => async)([11])");
t("async async", "(async async => async)(12) instanceof Promise");
t("async async line break", "async async\n=> 1");
t("line break", "var async = 1; async\n=> 1");
t("return line break", "(function () { return async\n=> 1 })");
t("escaped", "(\\u0061sync => async)(13)");
t("call named async", "var async = (x) => x * 3; async(14)");
t("module like await", "(async => async)(15)");
out.join("\n")
