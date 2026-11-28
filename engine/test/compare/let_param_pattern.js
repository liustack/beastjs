// Copyright (c) 2026 The liustack/beastjs Authors.
// SPDX-License-Identifier: MIT
// Use of this source code is governed by the MIT license in LICENSE at the
// root of this repository.
const out = [], print = (...a) => out.push(a.join(" "))
// Outside strict code a parameter may be named let, also inside a pattern of
// a function whose parameters have default values or patterns, which the
// compiler keeps in a scope of their own. A let or const declaration, a catch
// parameter and strict code still refuse the name. Each line is what Node 24
// prints.
function t(name, src) {
  let r;
  try { r = (0, eval)(src); r = JSON.stringify(r); } catch (e) { r = e.name; }
  print(name, r);
}
t("array", "function f([let]) { return let } f([1])");
t("object", "function f({let}) { return let } f({let: 2})");
t("array default", "function f([let = 3]) { return let } f([])");
t("object default", "function f({let = 4}) { return let } f({})");
t("renamed", "function f({a: let = 5}) { return let } f({})");
t("nested", "function f({a: [let = 6]}) { return let } f({a: []})");
t("after default", "function f(a = 1, [let]) { return let } f(1, [7])");
t("after default object", "function f(a = 1, {let}) { return let } f(1, {let: 8})");
t("rest", "function f(...[let]) { return let } f(9)");
t("arrow", "(([let = 10]) => let)([])");
t("arrow object", "(({let = 11}) => let)({})");
t("async arrow", "(async ([let = 12]) => let)([]) instanceof Promise");
t("generator", "(function* ([let = 13]) { yield let })([]).next().value");
t("method", "({ m([let = 14]) { return let } }).m([])");
t("body var", "function f([let = 15]) { var let = 16; return let } f([])");
t("closure", "function f([let = 17], g = () => let) { return g() } f([])");
t("var", "var [let = 18] = []; let");
t("assignment", "var let; ({let = 19} = {}); let");
t("duplicate", "function f([let = 1], let) {} 'accepted'");
t("strict", "'use strict'; function f([let = 1]) {} 'accepted'");
t("strict function", "function f([let = 1]) { 'use strict' } 'accepted'");
t("let declaration", "let {let} = {}; 'accepted'");
t("const declaration", "const [let] = [1]; 'accepted'");
t("catch", "try { throw [1] } catch ([let]) { 'accepted' }");
t("for let", "for (let [let] of []) ; 'accepted'");
out.join("\n")
