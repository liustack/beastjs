// Copyright (c) 2026 The liustack/beastjs Authors.
// SPDX-License-Identifier: MIT
// Use of this source code is governed by the MIT license in LICENSE at the
// root of this repository.
const out = [], print = (...a) => out.push(a.join(" "))
// The head of a for statement is parsed without the in operator up to its
// first ";", and so is the expression body of an arrow function there
// (ExpressionBody[~In]): "for (x => 0 in 1;;)" is a SyntaxError, as an arrow
// function is not a target of for in. Inside parentheses, brackets, a block
// body or a function, in is an operator again. Each line is what Node 24
// prints.
function t(name, src) {
  let r;
  try { r = Function(src)(); r = JSON.stringify(r); } catch (e) { r = e.name; }
  print(name, r);
}
t("expression", "for (x => 0 in 1;;) break;");
t("expression parens params", "for ((x) => 0 in 1;;) break;");
t("expression no params", "for (() => 0 in 1;;) break;");
t("async", "for (async x => 0 in 1;;) break;");
t("async parens", "for (async (x) => 0 in 1;;) break;");
t("var", "for (var f = x => 0 in 1;;) break;");
t("let", "for (let f = x => 0 in 1;;) break;");
t("const", "for (const f = x => 0 in 1;;) break;");
t("nested arrow", "for (x => y => 0 in 1;;) break;");
t("comma", "for (0, x => 0 in 1;;) break;");
t("conditional", "for (x => 0 ? 1 : 2 in 3;;) break;");
t("conditional middle", "var r; for (r = (x => 0 ? 'a' in {} : 2)(); ;) break; return r");
t("assignment", "var f; for (f = x => 0 in 1;;) break;");
t("in parentheses", "var r; for (r = (x => 0 in {})(); ;) break; return r");
t("body in parentheses", "var r; for (var f = x => ('a' in { a: 1 }); ;) { r = f(); break } return r");
t("body in brackets", "var r; for (var f = x => ['a' in { a: 1 }]; ;) { r = f(); break } return r");
t("body in object", "var r; for (var f = x => ({ v: 'a' in { a: 1 } }); ;) { r = f().v; break } return r");
t("body in call", "var r; for (var f = x => String('a' in { a: 1 }); ;) { r = f(); break } return r");
t("body in template", "var r; for (var f = x => `${'a' in { a: 1 }}`; ;) { r = f(); break } return r");
t("block body", "var r; for (var f = x => { return 'a' in { a: 1 } }; ;) { r = f(); break } return r");
t("block body then in", "for (x => {} in 1;;) break;");
t("function body", "var r; for (var f = x => function () { return 'a' in { a: 1 } }; ;) { r = f()(); break } return r");
t("default value in", "var r; for (var f = (a = 'a' in { a: 1 }) => a; ;) { r = f(); break } return r");
t("arrow then semicolon", "var r; for (var f = x => x + 1; ;) { r = f(1); break } return r");
t("test clause", "var r; for (; (r = x => 'a' in { a: 1 }); ) break; return r()");
t("update clause", "var n = 0, f; for (; n < 1; f = x => 'a' in { a: 1 }) n++; return f()");
t("for in right side", "var r = []; for (var a in x => 0 in 1) r.push(a); return r");
t("for of right side", "var r = []; for (var a of [x => 'a' in { a: 1 }]) r.push(a()); return r");
t("for in var initializer", "var r = []; for (var f = x => 0 in { a: 1 }) r.push(f); return r");
t("for of arrow", "for (x => 0 of []) ;");
t("outside for", "var f = x => 'a' in { a: 1 }; return f()");
t("generator yield", "var g = function* () { for (yield x => 0 in 1;;) break; }; g().next(); return 1");
t("strict", "'use strict'; for (x => 0 in 1;;) break;");
out.join("\n")
