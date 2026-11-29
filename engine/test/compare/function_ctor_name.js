// Copyright (c) 2026 The liustack/beastjs Authors.
// SPDX-License-Identifier: MIT
// Use of this source code is governed by the MIT license in LICENSE at the
// root of this repository.
const out = [], print = (...a) => out.push(a.join(" "))
// A function made by Function is named anonymous, but its code has no
// binding of that name (CreateDynamicFunction), so anonymous inside it is a
// variable of the global object, as in any other code. The same for the
// constructors of generators, async functions and async generators. Each
// line is what Node 24 prints.
const G = Object.getPrototypeOf(function* () {}).constructor;
const A = Object.getPrototypeOf(async function () {}).constructor;
const AG = Object.getPrototypeOf(async function* () {}).constructor;
function t(name, f) {
  let r;
  try { r = f(); r = typeof r === "function" ? "function" : JSON.stringify(r); } catch (e) { r = e.name; }
  print(name, r);
}
t("body", () => Function("return typeof anonymous")());
t("inner function", () => Function("return function () { return typeof anonymous }")()());
t("inner arrow", () => Function("return () => typeof anonymous")()());
t("inner eval", () => Function("return function () { eval(''); return typeof anonymous }")()());
t("body eval", () => Function("eval(''); return typeof anonymous")());
t("eval reads", () => Function("return eval('typeof anonymous')")());
t("strict body", () => Function("'use strict'; return typeof anonymous")());
t("generator", () => G("yield typeof anonymous")().next().value);
t("async", () => { const o = {}; A("o", "o.v = typeof anonymous")(o); return o.v });
t("async generator", () => { const o = {}; AG("o", "o.v = typeof anonymous; yield")(o).next(); return o.v });
t("global anonymous", () => { globalThis.anonymous = 5; try { return Function("return anonymous")() } finally { delete globalThis.anonymous } });
t("global anonymous with eval", () => { globalThis.anonymous = 6; try { return Function("eval(''); return anonymous")() } finally { delete globalThis.anonymous } });
t("parameter", () => Function("anonymous", "return anonymous")(7));
t("var", () => Function("var anonymous = 8; return anonymous")());
t("function declaration", () => Function("function anonymous() { return 9 } return anonymous()")());
t("sloppy write", () => { try { return Function("anonymous = 10; return typeof anonymous")() } finally { delete globalThis.anonymous } });
t("strict write", () => Function("'use strict'; anonymous = 11")());
t("strict inner write", () => Function("return () => { 'use strict'; anonymous = 12 }")()());
t("name", () => Function("").name);
t("callee name", () => Function("return arguments.callee.name")());
t("toString", () => Function("a", "return a").toString());
t("constructor", () => (function () {}).constructor("return typeof anonymous")());
t("in eval", () => eval("Function('return typeof anonymous')")());
t("named function expression", () => (function anonymous() { return typeof anonymous })());
out.join("\n")
