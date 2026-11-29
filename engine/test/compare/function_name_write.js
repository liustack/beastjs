// Copyright (c) 2026 The liustack/beastjs Authors.
// SPDX-License-Identifier: MIT
// Use of this source code is governed by the MIT license in LICENSE at the
// root of this repository.
const out = [], print = (...a) => out.push(a.join(" "))
// The name of a function expression is an immutable binding: strict code that
// writes it throws a TypeError, whatever the mode of the function it names,
// and sloppy code that writes it changes nothing. The strict code here is an
// arrow function or a function with "use strict" inside a sloppy function, a
// class body, and the inner functions and the direct evals of a strict
// function. A logical assignment that does not write throws nothing, inside a
// with statement too. Each line is what Node 24 prints.
function t(name, src) {
  let r;
  try { r = (0, eval)(src); r = typeof r === "function" ? "function" : typeof r === "string" ? r : JSON.stringify(r); } catch (e) { r = e.name; }
  print(name, r);
}
const sloppy = (body) => "(function f() { try { " + body + "; return 'no error ' + typeof f } catch (e) { return e.name } })()";
const strict = (body) => "(function f() { 'use strict'; try { " + body + "; return 'no error ' + typeof f } catch (e) { return e.name } })()";
t("sloppy write", sloppy("f = 1"));
t("sloppy arrow", sloppy("(() => { f = 1 })()"));
t("sloppy +=", sloppy("f += 1"));
t("strict write", strict("f = 1"));
t("strict arrow in sloppy", sloppy("(() => { 'use strict'; f = 1 })()"));
t("strict function in sloppy", sloppy("(function () { 'use strict'; f = 1 })()"));
t("strict nested arrows", sloppy("(() => () => { 'use strict'; f = 1 })()()"));
t("strict arrow +=", sloppy("(() => { 'use strict'; f += 1 })()"));
t("strict arrow ++", sloppy("(() => { 'use strict'; f++ })()"));
t("strict arrow &&=", sloppy("(() => { 'use strict'; f &&= 1 })()"));
t("strict arrow ||=", "(function f() { return (() => { 'use strict'; return f ||= 1 })() === f })()");
t("strict arrow pattern", sloppy("(() => { 'use strict'; [f] = [1] })()"));
t("strict arrow for of", sloppy("(() => { 'use strict'; for (f of [1]); })()"));
t("class method", sloppy("class K { static m() { f = 1 } } K.m()"));
t("with and strict arrow ||=", "(function f() { with ({}) { return typeof (() => { 'use strict'; return f ||= 0 })() } })()");
t("with and strict arrow ??=", "(function f() { with ({}) { return typeof (() => { 'use strict'; return f ??= 0 })() } })()");
t("with and strict function ||=", "(function f() { with ({}) { return typeof (function () { 'use strict'; return f ||= 0 })() } })()");
t("with holding f ||=", "(function f() { var o = { f: 0 }; with (o) { (() => { 'use strict'; f ||= 1 })() } return o.f })()");
t("with holding f", "(function f() { var o = { f: 0 }; with (o) { (() => { 'use strict'; f = 1 })() } return o.f })()");
t("eval in strict", strict("eval(''); f = 1"));
t("eval in strict, arrow", strict("eval(''); (() => { f = 1 })()"));
t("eval in strict, function", strict("eval(''); (function () { f = 1 })()"));
t("eval in strict, arrow ++", strict("eval(''); (() => { f++ })()"));
t("eval in strict, named function", strict("eval(''); (function g() { f = 1 })()"));
t("eval in strict, arrow ||=", "(function f() { 'use strict'; eval(''); return (() => f ||= 1)() === f })()");
t("write in strict eval", strict("eval('f = 1')"));
t("arrow in strict eval", strict("eval('(() => { f = 1 })()')"));
t("function in strict eval", strict("eval('(function () { f = 1 })()')"));
t("sloppy eval writes", sloppy("eval('f = 1')"));
out.join("\n")
