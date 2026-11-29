// Copyright (c) 2026 The liustack/beastjs Authors.
// SPDX-License-Identifier: MIT
// Use of this source code is governed by the MIT license in LICENSE at the
// root of this repository.
const out = [], print = (...a) => out.push(a.join(" "))
// The parameters given to Function, and its body, must each be valid on
// their own (CreateDynamicFunction): a comment, a template or a parenthesis
// in one may not reach into the other, and the body may not close the
// function early. The same for the constructors of generators, async
// functions and async generators. Each line is what Node 24 prints.
const ctors = {
  F: Function,
  G: Object.getPrototypeOf(function* () {}).constructor,
  A: Object.getPrototypeOf(async function () {}).constructor,
  AG: Object.getPrototypeOf(async function* () {}).constructor,
};
function t(name, f) {
  let r;
  try { r = f(); r = typeof r === "function" ? "function" : JSON.stringify(r); } catch (e) { r = e.name; }
  print(name, r);
}
const bad = [
  ["comment", "/*", "*/) {"],
  ["line comment", "//", ") {"],
  ["template", "a = `", "` ) {"],
  ["close early", ") { var x = function (", "} "],
  ["function in default", "x = function (", "}) {"],
  ["body closes", "}), (function () {"],
  ["body closes and calls", "})(); (function () {"],
  ["body comment out", "}) /*"],
  ["params comment to body", "a /*", "*/ ) { return 1"],
  ["params string", "a = '", "') {"],
  ["params paren", "a = (", ") => 0"],
  ["params regexp", "a = /", "/) {"],
];
for (const [name, ...args] of bad)
  for (const k in ctors) t(k + " " + name, () => ctors[k](...args));
t("F comment in params", () => Function("a /* c */", "b // d", "return a + b")(1, 2));
t("F line comment last param", () => Function("a // c", "return a")(3));
t("F trailing comma", () => Function("a,", "return a")(4));
t("F params across arguments", () => Function("a = (1", "2)", "return a")());
t("F paren in string", () => Function("a = ')'", "return a")());
t("F brace in body string", () => Function("return '}'")());
t("F template in default", () => Function("a = `x${1}`", "return a")());
t("F function in default", () => Function("a = function () { return 5 }", "return a()")());
t("F arrow in default", () => Function("a = (b) => b + 1", "return a(5)")());
t("F pattern", () => Function("{ a, b }", "[c]", "return a + b + c")({ a: 1, b: 2 }, [3]));
t("F rest", () => Function("...a", "return a.length")(1, 2, 3));
t("F body line comment", () => Function("return 7 // c")());
t("F body html comment", () => Function("<!-- c\nreturn 8")());
t("F body html close comment", () => Function("--> c\nreturn 9")());
t("F no arguments", () => Function()());
t("F empty body", () => Function("a", "")(1));
t("F strict body", () => Function("'use strict'; return this")());
t("F strict non simple", () => Function("a = 1", "'use strict'"));
t("F non string", () => Function({ toString() { return "a" } }, { toString() { return "return a * 2" } })(5));
t("F toString", () => Function("a", "b", "return a").toString());
t("F latin1 name", () => Function("é", "return é")(10));
t("F astral name", () => Function("\u{1d465}", "return \u{1d465}")(11));
t("F astral in string", () => Function("a = '\u{1f600}'", "return a.length")());
t("F lone surrogate", () => Function("a = '\ud800'", "return a.length")());
t("F lone surrogate then comment", () => Function("a = '\ud800' /*", "*/) {"));
t("F astral then comment", () => Function("\u{1d465} /*", "*/) {"));
t("F astral body", () => Function("a", "return a + '\u{1f600}'")("x").length);
t("F many params", () => Function(Array.from({ length: 300 }, (_, i) => "p" + i).join(","), "return p299")(...Array(300).keys()));
t("F constructor", () => (function () {}).constructor("return 12")());
t("F in eval", () => eval("Function('/*', '*/) {')"));
t("G valid", () => ctors.G("a", "yield a")(13).next().value);
t("G yield in params", () => ctors.G("a = yield", ""));
t("A await in params", () => ctors.A("a = await 1", ""));
t("AG valid", () => typeof ctors.AG("a", "yield a")(14).next);
out.join("\n")
