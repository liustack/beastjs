// Copyright (c) 2026 The liustack/beastjs Authors.
// SPDX-License-Identifier: MIT
// Use of this source code is governed by the MIT license in LICENSE at the
// root of this repository.
// A comment "//# sourceURL=NAME" (or the old "//@ sourceURL=NAME") gives the
// code it is in the file name NAME, in its stack frames and in its syntax
// errors, as in V8: one space after the "#", the name up to the next space,
// nothing but spaces after it, and the last such comment counts, one with
// no name or with more after it taking the name back. Lines count as before:
// the body of a function made by Function starts on line 3. A source with
// no such comment keeps <input>. Each line is the first frame of a stack.
const out = [], print = (...a) => out.push(a.join(" "));
const A = Object.getPrototypeOf(async function () {}).constructor;
const G = Object.getPrototypeOf(function* () {}).constructor;
function first(e) { return String(e.stack).split("\n")[0].trim() }
function t(name, f) {
  let r;
  try { r = f(); r = "no throw"; } catch (e) { r = first(e); }
  print(name + ":", r);
}
const thrower = "throw new Error('x')";
t("eval", () => eval(thrower + "\n//# sourceURL=ev.js"));
t("indirect eval", () => (0, eval)(thrower + "\n//# sourceURL=evi.js"));
t("eval, none", () => eval(thrower));
t("Function", () => Function("a", thrower + "\n//# sourceURL=fn.js")());
t("Function, none", () => Function("a", thrower)());
t("GeneratorFunction", () => G(thrower + "\n//# sourceURL=gen.js")().next());
t("in the parameters", () => Function("a //# sourceURL=params.js\n", thrower)());
t("old form", () => eval(thrower + "\n//@ sourceURL=old.js"));
t("first line", () => eval("//# sourceURL=top.js\n" + thrower));
t("after code", () => eval(thrower + " //# sourceURL=same.js"));
t("last wins", () => eval("//# sourceURL=a.js\n" + thrower + "\n//# sourceURL=b.js"));
t("spaces", () => eval(thrower + "\n//#\tsourceURL=  \u00a0sp.js \u3000"));
t("no space", () => eval(thrower + "\n//#sourceURL=nospace.js"));
t("two spaces", () => eval(thrower + "\n//#  sourceURL=two.js"));
t("block comment", () => eval(thrower + "\n/*# sourceURL=block.js */"));
t("in a string", () => eval("'\\n//# sourceURL=str.js'; " + thrower));
t("empty takes it back", () => eval("//# sourceURL=a.js\n" + thrower + "\n//# sourceURL="));
t("more after it takes it back", () => eval("//# sourceURL=a.js\n" + thrower + "\n//# sourceURL=b.js c"));
t("no = keeps it", () => eval("//# sourceURL=a.js\n" + thrower + "\n//# sourceURL"));
t("sourceMappingURL keeps it", () => eval("//# sourceURL=a.js\n" + thrower + "\n//# sourceMappingURL=a.map"));
t("control characters", () => eval(thrower + "\n//# sourceURL=a\x00b\x1bc\x85d"));
t("lone surrogate", () => eval(thrower + "\n//# sourceURL=a\ud800b"));
print("long name, length of the frame:", (() => { try { eval(thrower + "\n//# sourceURL=" + "n".repeat(1 << 16)) } catch (e) { return first(e).length } })());
t("syntax error after it", () => eval("//# sourceURL=syn.js\nvar a = ;"));
t("syntax error before it", () => eval("var a = ;\nb;\n//# sourceURL=late.js"));
t("syntax error in Function", () => Function("//# sourceURL=synfn.js\nvar a = ;"));
print("fileName:", eval("(function () {})\n//# sourceURL=f.js").fileName);
A("p", '"use strict";\n' + thrower + "\n//# sourceURL=/src/app.tsx")().catch(e => print("AsyncFunction:", first(e)));
() => out.join("\n")
