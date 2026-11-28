// Copyright (c) 2026 The liustack/beastjs Authors.
// SPDX-License-Identifier: MIT
// Use of this source code is governed by the MIT license in LICENSE at the
// root of this repository.
const out = [], print = (...a) => out.push(a.join(" "))
// The lookahead from a "(" where an arrow function may start, and from a "{"
// or "[" where a destructuring assignment may, stops at the first token right
// inside the bracket that no parameter list or assignment pattern can hold.
// Programs that are valid read as before: parameter lists and patterns of
// every kind, and objects, arrays and parentheses that only look like one at
// first. Programs that are not valid fail with a SyntaxError: an arrow
// function or a pattern the lookahead stopped in, errors inside the bracket
// and after it, and brackets nested in each other. The valid ones print what
// the engine printed before the change, and the others an error of the same
// type, whose text and place may differ.
function show(v) {
  if (typeof v === "function") return "function"
  try { return JSON.stringify(v) } catch (e) { return String(v) }
}
function run(src) {
  try {
    print(JSON.stringify(src), "->", show((0, eval)(src)))
  } catch (e) {
    const at = String(e.stack).split("\n").filter(l => l.includes(" at "))[0] || ""
    print(JSON.stringify(src), "->", e.name, e.message, "|", at.trim())
  }
}
var o = {a: 1, b: 2, c: 3}, arr = [[1, 2], [3, 4]], k = "a", t = s => s, f = () => o
class C { constructor() { this.x = 0 } }
for (const src of [
  // parameter lists, read to the end
  "((let) => let)(3)",
  "((async) => async)(4)",
  "((of) => of)(5)",
  "((yield) => yield)(6)",
  "((await) => await)(7)",
  "((static, get, set) => static + get + set)(1, 2, 3)",
  "((a, b = 1, ...c) => [a, b, c])(0, undefined, 2, 3)",
  "(({a, b: [c] = [2], ...d}, [e, , g] = [5, 6, 7]) => [a, c, d, e, g])({a: 1, x: 4})",
  "((a = (b, c) => b + c, {d = a(1, 2)} = {}) => d)()",
  "((a = /[)]/, b = `)${'('}`) => [a.source, b])()",
  "((a = {m() { return 1 }, get g() { return 2 }, [k]: 3}) => [a.m(), a.g, a.a])()",
  "((a,) => a)(8)",
  "(() => 9)()",
  "((...[a, b]) => a + b)(4, 5)",
  "(async (a, b = 1, ...c) => [a, b, c]) && 1",
  "(async () => 1) && 2",
  "(async function () {}) && 3",
  "(async) => 1",
  // parentheses that are no parameter list
  "(function () { return 10 })()",
  "(() => 11)()",
  "((a) => a)(12)",
  "(0, f)().a",
  "(o.a || o.b)",
  "(o.a, o.b)",
  "(/[(]/.test(\"(\"))",
  "(`${(1)}`)",
  "(o)",
  "(o).b",
  "(this === undefined)",
  "(typeof o)",
  "(new C).x",
  "(-1)",
  "(!0)",
  "(\"s\")",
  "(class {}) && 13",
  "((o))",
  "(o.a) = 14",
  // assignment patterns, read to the end
  "var a, b, c, d; [a, b] = [1, 2]; [a, b]",
  "var a; [(a)] = [3]; a",
  "var p = {}; ({a: p.x, b: p['y']} = o); [p.x, p.y]",
  "var p = {}; [p.x, p[k], ...p.r] = [1, 2, 3]; p",
  "var a; ({a: (a)} = o); a",
  "var q = {x: {}}; ({a: f().x} = o); f().x",
  "var q = {}; ({a: 's'.length} = o); 's'.length",
  "var q; ({a: t`x`.y} = o); 1",
  "var q; ({a: /r/.lastIndex} = o); 2",
  "var q; ({a: new C().x} = o); 3",
  "var q = {m() { ({a: super.x} = o); return 4 }}; q.m()",
  "var q = {m() { ({a: this.x} = o); return this.x }}; q.m()",
  "var v, w, u; ({[k]: v, 'b': w, 1: u} = {a: 1, b: 2, 1: 3}); [v, w, u]",
  "var v, w; ({a: v = 5, z: w = 6} = o); [v, w]",
  "var v, w; ({a: {b: v} = {b: 7}, ...w} = o); [v, w]",
  "var v, w, x; [{a: [v, {c: w}]}, ...[x]] = [{a: [1, {c: 2}]}, 3]; [v, w, x]",
  "var v, w; [v = 1, [w] = [2]] = []; [v, w]",
  "var v; [, , v] = [1, 2, 3]; v",
  "var v; ({async: v} = {async: 8}); v",
  "var get, set; ({get, set} = {get: 1, set: 2}); get + set",
  "var v; ({if: v} = {if: 9}); v",
  // objects and arrays that are no pattern
  "({get a() { return 1 }, set a(v) {}, [k + 1]: 2, async m() {}, *g() {}, async *h() {}}).a",
  "({a: 1, b: function () { return 2 }}).b()",
  "({a: f(), b: o.a + 1, c: o.a ? 1 : 2, d: () => 3}).b",
  "[1, 2, o.a + 1, f(), `x`, /y/, function () {}].length",
  "[{a: 1}, {b: 2}].length",
  "({a: 1}).a",
  "({'a': 1, 1: 2, [k]: 3}).a",
  "({...o}).c",
  "({a, b} = o, [a, b])",
  // for heads
  "var s = 0; for ([a, b] of arr) s += a * b; s",
  "var s = 0; for ({0: a} of arr) s += a; s",
  "var s = 0; for (const {length = (1, 2)} of arr) s += length; s",
  "var s = []; for (var [x, y = (0, 9)] of [[1]]) s.push(x, y); s",
  // arrow functions and patterns that are not valid
  "(function () {}) => 1",
  "(a || b) => 1",
  "(a, 1) => 1",
  "(...a, b) => 1",
  "(a.b) => 1",
  "(a)(b) => 1",
  "(a).x => 1",
  "(a, b)\n=> 1",
  "(this) => 1",
  "(1) => 1",
  "(\"s\") => 1",
  "(`t`) => 1",
  "(!a) => 1",
  "((a)) => 1",
  "(new C) => 1",
  "(a => b) => 1",
  "(a + b) => 1",
  "x = (a || b) => 1",
  "f((a || b) => 1)",
  "({a: 1} = x)",
  "[1] = x",
  "({a() {}} = x)",
  "[a + b] = x",
  "({get a() {}} = x)",
  "({...a, b} = x)",
  "[...a, b] = x",
  "({a: f()} = x)",
  "({\"a\"} = x)",
  "({a: b} = x) = y",
  "({a: this} = x)",
  "({a: !b} = x)",
  "({*g() {}} = x)",
  "({a: b + c, d: function () {}} = x)",
  "[f(), g] = x",
  "x = {m() {}} = y",
  // errors inside the bracket and after it
  "(function () { a b }) => 1",
  "(function () { a b })",
  "(a || ) => 1",
  "(a || b) + ;",
  "(a || b c)",
  "(0, function () { return }",
  "({a: 1, b: }) = x",
  "({a: 1, b: }",
  "[1, 2 3] = x",
  "[1, function () { a b }] = x",
  "({m() { a b }})",
  "((a || b) => 1) => 2",
  "(0, (a || b) => 1)",
  "(0, (a || b) => 1) => 2",
  "({a: 1, b: [1] = 2} = x)",
  "({a: 1, b: {c: f()} = 2} = x)",
  "((((function () {})))) => 1",
  "(class { x = (a || b) => 1 }) => 1",
  "(class { m() { a b } }) => 1",
  "(class { x = y z }) && 1",
  "'use strict'; (a || b) => 1",
  "'use strict'; ({a: 1} = x)",
  "'use strict'; (function () { 'use strict'; with (o) {} }) => 1",
  "function* g() { (yield || a) => 1 }",
  "async function h() { (await || a) => 1 }",
  "async function h() { ({a: await b} = x) }",
  // brackets the lookahead stopped in, nested, and an error in the innermost
  "(a, (b || c d), e f) => 1",
  "(a = (b || c d)) => 1",
  "(a, (b, (c || d e)) => 1) => 2",
  "(a, (b, (c || d e)) => 1)",
  "({a: 1, b: (c || d e)} = x)",
  "({a: 1, b: [f(), (c || d e)] = y} = x)",
  "[f(), [g(), (h || i j)]] = x",
  "[f(), [g(), (h || i j)] = y]",
  "(a, ".repeat(50) + "b c" + ")".repeat(50) + " => 1",
  "(a, ".repeat(50) + "b c" + ")".repeat(50),
  "(a, ".repeat(25) + "(b) => c, d e" + ")".repeat(25) + " => 1",
  // the first token of the bracket as the lexer reads it: escapes in
  // names, HTML comments in a script, and line comments that a line or
  // paragraph separator ends
  "var f = (function\\u0061) => 1; f()",
  "var f = (function\\u0061) => 1; const z;",
  "var f = (\\u0066unction) => 1; f()",
  "var f = (\\u0061, b) => a + b; f(1, 2)",
  "var f = (a\\u0062) => ab; f(7)",
  "var f = (\\u{61}) => a; f(9)",
  "var f = (ä) => ä; f(8)",
  "var f = (\n--> comment\nx) => 1; f()",
  "var f = (\n--> comment\nx) => 1; const z;",
  "var f = (\n<!-- comment\nx) => 1; f()",
  "var f = (<!-- comment\nx) => 1; f()",
  "var y = 2; var x = (y-->0); x",
  "var x = (-->0); x",
  "var f = (// x) => 1\n+0; f()",
  "var f = (// x) => 1\n+0; f()",
  "var f = (// x) => 1\n; const z;",
  "var f = (/* */x) => 1; f()",
  "var f = (/*   */ x) => 1; f()",
  "var f = (// c\n x) => 1; f()",
  "var f = (/* c */ x, y) => x; f(2)",
  "var a; [/* */a] = [3]; a",
  "var a; ({/* c */a} = {a: 4}); a",
  "var a; ({\\u0061} = {a: 5}); a",
  "var a; [\n--> c\na] = [6]; a",
  "var a; [// a] = [6]; a",
  "(// 0);".repeat(30) + "1",
  "(/* */0);".repeat(30) + "1",
  "(0,".repeat(30) + ";",
  "(a,".repeat(30) + ";",
  // an error inside a function or a class inside a bracket the parse
  // goes back to
  "(function(){ return {x:1, y:(0 + )} }) => 0",
  "(class { a = {x: (0 + )} }) => 0",
  "(class A { m() { return (0 + ) } }) => 0",
  "(class { a = (0 + ) }, b) => 0",
  "[0 + (class { a = (0 + ) })] = 0",
  "({a: 0 + (class { b = {c: (0 + )} })} = 0)",
  // the second review: a bracket the lookahead stopped in is parsed once
  "(010, class { a = (0 + ) }) => 0",
  "(0, [a, ...b, c] = []) => 1",
  "(0, ({...a, b} = {})) => 1",
  "(0, {a:1,b:class { x = (0 + ) }}) => 0",
  "[0,".repeat(30) + "0" + "].x=1".repeat(30),
  "(0,".repeat(30) + "]",
  "[a,".repeat(30) + ")",
]) run(src)
// sources too long to print, by name
for (const [name, src] of [
  ["16500 classes in the targets of a pattern", "[" + "class{}.x,".repeat(16500) + "0+1]=[]"],
  ["3000 parentheses after a number in parameters", "(0, " + "(".repeat(3000) + "0" + ")".repeat(3000) + ") => 1"],
  ["3000 parentheses in a class field after a legacy octal number",
   "(010, class { a = " + "(".repeat(3000) + "0" + ")".repeat(3000) + "}) => 1"],
  ["3000 parentheses in a pattern", "[0 + " + "(".repeat(3000) + "0" + ")".repeat(3000) + "] = 1"],
]) {
  try {
    print(name, "->", show((0, eval)(src)))
  } catch (e) {
    print(name, "->", e.name)
  }
}
out.join("\n")
