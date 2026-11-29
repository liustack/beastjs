// Copyright (c) 2026 The liustack/beastjs Authors.
// SPDX-License-Identifier: MIT
// Use of this source code is governed by the MIT license in LICENSE at the
// root of this repository.
const out = [], print = (...a) => out.push(a.join(" "))
// The source text of a bound function is that of a function with no name:
// "bound f", the name it gets, is not a name a function can be declared
// with (NativeFunction in Function.prototype.toString). Other built-in
// functions keep their names. The spaces and line breaks are put together,
// since Node writes the text on one line. Each line is what Node 24 prints.
function t(name, f) {
  let r;
  try { r = JSON.stringify(f()); } catch (e) { r = e.name; }
  print(name, r);
}
const str = (f) => Function.prototype.toString.call(f).replace(/\s+/g, " ");
t("named", () => str(function unbound() { "body" }.bind()));
t("anonymous", () => str(function () {}.bind()));
t("arrow", () => str((() => 1).bind()));
t("async", () => str((async function a() {}).bind()));
t("generator", () => str((function* g() {}).bind()));
t("async generator", () => str((async function* ag() {}).bind()));
t("class", () => str((class K {}).bind()));
t("method", () => str(({ m() {} }).m.bind()));
t("bound twice", () => str(function u() {}.bind().bind()));
t("bound native", () => str(Math.max.bind()));
t("bound with arguments", () => str(function v(a, b) {}.bind(null, 1)));
t("name defined", () => str(Object.defineProperty(function () {}.bind(), "name", { value: "ok" })));
t("name with space", () => str(Object.defineProperty(function () {}.bind(), "name", { value: "x y" })));
t("name deleted", () => { const b = function w() {}.bind(); delete b.name; return str(b) });
t("name getter", () => { let n = 0; const b = Object.defineProperty(function () {}.bind(), "name", { get() { n++; return "g" } }); return [str(b), n] });
t("bound proxy", () => str(Function.prototype.bind.call(new Proxy(function p() {}, {}))));
t("proxy of bound", () => str(new Proxy(function q() {}.bind(), {})));
t("name still bound", () => function unbound() {}.bind().name);
t("toString method", () => function z() {}.bind().toString().replace(/\s+/g, " "));
t("String", () => String(function z() {}.bind()).replace(/\s+/g, " "));
t("native", () => str(Math.max));
t("native getter", () => str(Object.getOwnPropertyDescriptor(Map.prototype, "size").get));
t("native symbol", () => str(Symbol.prototype[Symbol.toPrimitive]));
t("native constructor", () => str(Array));
t("source function", () => str(function s(a) { return a }));
out.join("\n")
