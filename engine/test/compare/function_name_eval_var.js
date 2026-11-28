// Copyright (c) 2026 The liustack/beastjs Authors.
// SPDX-License-Identifier: MIT
// Use of this source code is governed by the MIT license in LICENSE at the
// root of this repository.
const out = [], print = (...a) => out.push(a.join(" "))
// The name of a function expression is bound in a scope around the function:
// a var of the function with the same name hides it, and so does a var or a
// function that a sloppy direct eval in the function declares, in the
// function itself and in the functions inside it. A direct eval in the
// function or in a function inside it leaves a var of the function as it is.
// Each line is what Node 24 prints.
function t(name, src) {
  let r;
  try { r = (0, eval)(src); r = typeof r === "function" ? "function" : r === undefined ? "undefined" : JSON.stringify(r); } catch (e) { r = e.name; }
  print(name, r);
}
t("eval var", "(function f() { eval('var f = 2'); return f })()");
t("eval var, arrow reads", "(function f() { eval('var f = 2'); return (() => f)() })()");
t("eval var, write", "(function f() { eval('var f = 2'); f = 3; return f })()");
t("eval var, no value", "(function f() { eval('var f'); return f })()");
t("eval var, typeof", "(function f() { eval('var f = 2'); return [typeof f, typeof eval('f')] })()");
t("eval var, arrow writes", "(function f() { eval('var f = 2'); (() => { f = 1 })(); return f })()");
t("eval var, strict arrow writes", "(function f() { eval('var f = 2'); (() => { 'use strict'; f = 1 })(); return f })()");
t("eval var, with writes", "(function f() { eval('var f = 2'); with ({}) { f = 4 } return f })()");
t("eval var, delete", "(function f() { eval('var f = 2'); return [delete f, typeof f] })()");
t("eval function", "(function f() { eval('function f() { return 9 }'); return f() })()");
t("eval in inner function", "(function f() { return (function () { eval('var f = 3'); return f })() })()");
t("eval in parameters", "(function f(a = eval('var f = 2'), b = f) { return b })()");
t("eval in parameters, body", "(function f(a = eval('var f = 2')) { return f })()");
t("eval without var", "(function f() { eval(''); return f })()");
t("eval without var, delete", "(function f() { eval(''); return [delete f, typeof f] })()");
t("eval writes", "(function f() { eval('f = 5'); return f })()");
t("var and eval", "(function f() { var f = 6; eval(''); return f })()");
t("var and eval in inner function", "(function f() { var f = 6; (function () { eval('') })(); return f })()");
t("var, inner function reads with eval", "(function f() { var f = 6; return (function () { eval(''); return f })() })()");
t("argument and eval", "(function f(f) { eval(''); return f })(7)");
t("inner eval, no var", "(function f() { (function () { eval('') })(); return f })()");
t("strict eval var", "(function f() { 'use strict'; eval('var f = 2'); return f })()");
out.join("\n")
