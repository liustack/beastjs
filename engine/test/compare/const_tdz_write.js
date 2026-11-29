// Copyright (c) 2026 The liustack/beastjs Authors.
// SPDX-License-Identifier: MIT
// Use of this source code is governed by the MIT license in LICENSE at the
// root of this repository.
const out = [], print = (...a) => out.push(a.join(" "))
// A write to a const, or to the name of a class from its heritage, before it
// is initialized throws a ReferenceError, as a read does, from the function
// that holds it, from a closure, through a with statement and in every kind
// of assignment. After it is initialized the write throws a TypeError. The
// right side of a write comes before its error, inside a with statement too,
// where the const is declared in the block of the with. Each line is what
// Node 24 prints.
function t(name, src) {
  let r;
  try { r = (0, eval)(src); } catch (e) { r = e.name; }
  print(name, r);
}
const tdz = (body) => "(function () { try { " + body + " } catch (e) { return e.name } const x = 0 })()";
t("=", tdz("x = 1"));
t("+=", tdz("x += 1"));
t("++", tdz("x++"));
t("??=", tdz("x ??= 1"));
t("pattern", tdz("[x] = [1]"));
t("for in", tdz("for (x in { a: 1 }) ;"));
t("closure", tdz("(() => { x = 1 })()"));
t("closure +=", tdz("(() => { x += 1 })()"));
t("eval", tdz("eval('x = 1')"));
t("with =", tdz("with ({}) { x = 1 }"));
t("with +=", tdz("with ({}) { x += 1 }"));
t("with ++", tdz("with ({}) { x++ }"));
t("with ||=", tdz("with ({}) { x ||= 1 }"));
t("with read", tdz("with ({}) { x }"));
t("with closure", tdz("with ({}) { (() => { x = 1 })() }"));
const inWith = (body) => "var n = 0; try { with ({}) { " + body + "; const x = 0 } } catch {} n";
t("with block, right side", inWith("x = (n++, 1)"));
t("with block, right side throws", "try { with ({}) { x = JSON.parse('!'); const x = 0 } } catch (e) { e.name }");
t("with block, pattern", inWith("[x] = [n++]"));
t("with block, object pattern", inWith("({ a: x } = { a: n++ })"));
t("with block, default", inWith("[x = n++] = []"));
t("with block, for of", inWith("for (x of [n++]) ;"));
t("with block, iterator", inWith("[x] = { [Symbol.iterator]() { return { next() { n++; return { value: 1, done: false } }, return() { return {} } } } }"));
t("with block, +=", inWith("x += (n++, 1)"));
t("with block, ||=", inWith("x ||= (n++, 1)"));
t("with block, closure", inWith("(() => { x = (n++, 1) })()"));
t("let with", "(function () { try { with ({}) { x = 1 } } catch (e) { return e.name } let x = 0 })()");
t("right side first", "(function () { var n = 0; try { x = (n++, 1) } catch (e) { return e.name + n } const x = 0 })()");
t("initialized", "(function () { const x = 0; try { x = 1 } catch (e) { return e.name } })()");
t("initialized with", "(function () { const x = 0; try { with ({}) { x = 1 } } catch (e) { return e.name } })()");
t("initialized closure", "(function () { const x = 0; try { (() => { x = 1 })() } catch (e) { return e.name } })()");
t("for of const", "(function () { try { for (const x of [1]) { x = 2 } } catch (e) { return e.name } })()");
t("class heritage", "(function () { try { class C extends (C = 1, Object) {} } catch (e) { return e.name } })()");
t("class heritage arrow", "(function () { try { class C extends (() => { C = 1; return Object })() {} } catch (e) { return e.name } })()");
t("class name later", "(function () { var g; try { class C extends (g = () => { C = 1 }, Object) {} g() } catch (e) { return e.name } return 'no error' })()");
t("global", "try { gx1 = 1 } catch (e) { e.name } const gx1 = 0;");
t("global with", "try { with ({}) { gx2 = 1 } } catch (e) { e.name } const gx2 = 0;");
t("global let", "try { gx3 = 1 } catch (e) { e.name } let gx3 = 0;");
out.join("\n")
