// Copyright (c) 2026 The liustack/beastjs Authors.
// SPDX-License-Identifier: MIT
// Use of this source code is governed by the MIT license in LICENSE at the
// root of this repository.
const out = [], print = (...a) => out.push(a.join(" "))
// The name of a function expression is bound in a scope around the function.
// The parameters do not see the vars of its body, so a direct eval in a
// parameter default, or in a function made there, finds the name even when
// the body has a var of the same name. A direct eval in the body that
// declares no var finds the name too. Each line is what Node 24 prints.
function t(name, src) {
  let r;
  try { r = (0, eval)(src); r = typeof r === "function" ? "function" : typeof r === "string" ? r : JSON.stringify(r); } catch (e) { r = e.name; }
  print(name, r);
}
t("eval in a default", "(function f(x = eval('f')) { var f; return typeof x })()");
t("eval in a default, typeof", "(function f(x = eval('typeof f')) { var f = 1; return x })()");
t("eval in a default, body var set", "(function f(x = eval('f')) { var f = 2; return [typeof x, f].join() })()");
t("eval in a default, body function", "(function f(x = eval('f')) { function f() {} return x === f })()");
t("eval in a default, write", "(function f(x = eval('f = 1; f')) { var f; return typeof x })()");
t("eval in a default, no body var", "(function f(x = eval('f')) { return typeof x })()");
t("arrow in a default", "(function f(x = () => f) { var f; return typeof x() })()");
t("arrow in a default, write", "(function f(x = () => { f = 1; return f }) { var f; return typeof x() })()");
t("default reads the name", "(function f(x = f) { var f; return typeof x })()");
t("eval in an arrow of a default", "(function f(x = () => eval('f')) { var f; return typeof x() })()");
t("eval in an arrow of a default, called in the body", "(function f(x = () => eval('f')) { var f = 4; return typeof x() })()");
t("eval in a function of a default", "(function f(x = function () { return eval('f') }) { var f; return typeof x() })()");
t("eval of arguments in a default", "(function f(x = eval('arguments.length')) { var f; return x })()");
t("eval in the body, no var", "(function f() { eval(''); return f })()");
t("eval in the body, delete", "(function f() { eval(''); return [delete f, typeof f] })()");
t("eval in the body writes", "(function f() { eval('f = 5'); return f })()");
t("eval in an inner function", "(function f() { return (function () { eval('var f = 3'); return f })() })()");
t("eval in an inner function, no var", "(function f() { (function () { eval('') })(); return f })()");
t("strict eval var", "(function f() { 'use strict'; eval('var f = 2'); return f })()");
out.join("\n")
