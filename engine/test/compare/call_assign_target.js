// Copyright (c) 2026 The liustack/beastjs Authors.
// SPDX-License-Identifier: MIT
// Use of this source code is governed by the MIT license in LICENSE at the
// root of this repository.
const out = [], print = (...a) => out.push(a.join(" "))
// Outside strict code a call may be the target of =, of a compound assignment,
// of ++ and -- and of for in and for of: the program compiles, and the
// assignment calls the function and then throws a ReferenceError, before the
// right side (Runtime Errors for Function Call Assignment Targets, Annex B of
// ECMA-262). That holds for a direct eval and a call with a spread too. A
// logical assignment, a pattern, an optional call, a tagged template and new
// stay SyntaxErrors. Each line is what Node 24 prints, but those marked spec:,
// where Node 24 also compiles a call as a target in strict code, which
// ECMA-262 makes a SyntaxError.
function compile(name, src) {
  let r;
  try { (0, eval)("(function () { " + src + " })"); r = "compiles"; } catch (e) { r = e.name; }
  print(name, r);
}
function run(name, src) {
  let r;
  globalThis.n = 0;
  globalThis.f = function () { n++; return {}; };
  try { (0, eval)(src); r = "no error"; } catch (e) { r = e.name; }
  print(name, r, n);
}
compile("call =", "f() = 1");
compile("call +=", "f() += 1");
compile("call **=", "f() **= 1");
compile("call ++", "f()++");
compile("call --", "f()--");
compile("++ call", "++f()");
compile("-- call", "--f()");
compile("for in", "for (f() in {}) ;");
compile("for of", "for (f() of []) ;");
compile("method =", "o.m() = 1");
compile("call of call =", "f()() = 1");
compile("parenthesized =", "(f()) = 1");
compile("async name =", "async() = 1");
compile("eval =", "eval() = 1");
compile("eval ++", "eval()++");
compile("++ eval", "++eval()");
compile("eval +=", "eval('x') += 1");
compile("eval for of", "for (eval() of []) ;");
compile("parenthesized eval =", "(eval)() = 1");
compile("eval in with =", "with ({}) eval() = 1");
compile("spread =", "f(...a) = 1");
compile("spread method =", "o.m(...a) = 1");
compile("spread eval =", "eval(...a) = 1");
compile("spread ++", "f(...a)++");
compile("member of call =", "f().x = 1");
compile("logical", "f() &&= 1");
compile("logical eval", "eval() ||= 1");
compile("logical spread", "f(...a) ??= 1");
compile("array pattern", "[f()] = []");
compile("object pattern", "({a: f()} = {})");
compile("eval pattern", "[eval()] = []");
compile("spread pattern", "[f(...a)] = []");
compile("optional", "f?.() = 1");
compile("optional eval", "eval?.() = 1");
compile("optional method", "o?.m() = 1");
compile("tagged", "f`x` = 1");
compile("new", "new f() = 1");
compile("new spread", "new f(...a) = 1");
compile("import", "import('x') = 1");
compile("strict spec:", "'use strict'; f() = 1");
compile("strict eval spec:", "'use strict'; eval() = 1");
compile("strict spread spec:", "'use strict'; f(...a) = 1");
run("run =", "f() = (n += 10, 1)");
run("run +=", "f() += (n += 10, 1)");
run("run ++", "f()++");
run("run ++ before", "++f()");
run("run for in", "for (f() in {a: 1}) ;");
run("run for in empty", "for (f() in {}) ;");
run("run for of", "for (f() of [1]) ;");
run("run eval =", "eval('n++') = (n += 10, 1)");
run("run eval ++", "eval('n++')++");
run("run eval spread =", "eval(...['n++']) = (n += 10, 1)");
run("run spread =", "f(...[1]) = (n += 10, 1)");
run("run spread method =", "({ m: f }).m(...[1]) = (n += 10, 1)");
run("run spread ++", "f(...[])++");
run("run eval for of", "for (eval('n++; 0') of [1, 2]) ;");
out.join("\n")
