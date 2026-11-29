// Copyright (c) 2026 The liustack/beastjs Authors.
// SPDX-License-Identifier: MIT
// Use of this source code is governed by the MIT license in LICENSE at the
// root of this repository.
const out = [], print = (...a) => out.push(a.join(" "))
// super[key] reads the prototype of the home object after the key is
// evaluated (MakeSuperPropertyReference comes after the Expression): a key
// that changes that prototype changes where the property is looked up, and
// one that sets it to null makes the access throw a TypeError. super.name,
// and super[key] for the right side of an assignment, read the prototype
// before. Each line is what Node 24 prints: the result, the calls of k and
// the setters, and the own properties of the object, but for the lines marked
// spec:, where Node reads the prototype after the right side of the
// assignment and the standard before it.
function fresh(to) {
  const log = [];
  class A { m(...a) { return "A" + a.length } set s(v) { log.push("A.s=" + v) } static sm() { return "A" } }
  class B { m(...a) { return "B" + a.length } set s(v) { log.push("B.s=" + v) } static sm() { return "B" } }
  A.prototype.x = "A"; B.prototype.x = "B"; A.prototype.n = 1; B.prototype.n = 10;
  A.x = "A"; B.x = "B";
  const s = { log };
  // k moves the prototype of s.target to the one of B, or to null
  const k = (key) => {
    log.push("k");
    Object.setPrototypeOf(s.target, to === "B" ? (s.target === E ? B : B.prototype) : null);
    return key;
  };
  class E extends A {
    get(v) { return super[k("x")] }
    call() { return super[k("m")](1) }
    tag() { return super[k("m")]`a${1}` }
    optcall() { return super[k("m")]?.() }
    set() { super[k("s")] = 5 }
    setnew() { super[k("y")] = 5; return this.y }
    compound() { super[k("n")] += 1; return this.n }
    postfix() { return [super[k("n")]++, this.n] }
    prefix() { return [++super[k("n")], this.n] }
    or() { return [super[k("n")] ||= 99, this.n] }
    and() { return [super[k("n")] &&= 2, this.n] }
    nullish() { return [super[k("z")] ??= 7, this.z] }
    del() { return delete super[k("x")] }
    array() { [super[k("y")]] = [6]; return this.y }
    object() { ({ a: super[k("y")] } = { a: 7 }); return this.y }
    forof() { for (super[k("y")] of [8]); return this.y }
    forin() { for (super[k("y")] in { q: 1 }); return this.y }
    arrow() { return (() => super[k("x")])() }
    nested() { return super[super[k("x")] === "B" ? "n" : "x"] }
    rhs() { super["s"] = k(5) }
    rhskey() { super[k("s")] = k(5) }
    dotrhs() { super.s = k(5) }
    dotcall() { return super.m(k(1)) }
    typeofkey() { return typeof super[k("x")] }
    inkey() { return super[k("x") in {}] }
    commakey() { return super[(k(), "x")] }
    constkey() { return super["x"] }
    numkey() { return super[0] }
    get gx() { return super[k("x")] }
    static st() { return super[k("x")] }
    static stcall() { return super[k("sm")]() }
  }
  class F extends A { y = super[k("x")] }
  s.E = E; s.F = F; s.target = E.prototype;
  s.lit = { __proto__: A.prototype, f() { return super[k("x")] } };
  return s;
}
function t(name, f) {
  let r;
  try { r = f(); r = typeof r === "function" ? "function" : JSON.stringify(r); } catch (e) { r = e.name; }
  print(name, r);
}
function own(o) { return Object.keys(o).map((p) => p + "=" + o[p]).join(",") }
const names = ["get", "call", "tag", "optcall", "set", "setnew", "compound", "postfix", "prefix", "or", "and",
  "nullish", "del", "array", "object", "forof", "forin", "arrow", "nested", "rhs", "rhskey", "dotrhs", "dotcall",
  "typeofkey", "inkey", "commakey", "constkey", "numkey"];
for (const to of ["B", null]) {
  for (const n of names) {
    t(n + " " + to + (n === "rhs" || n === "dotrhs" ? " spec:" : ""), () => {
      const s = fresh(to), o = new s.E();
      let r;
      try { r = o[n](); } catch (e) { r = e.name; }
      return [r, s.log.join(","), own(o)];
    });
  }
  t("getter " + to, () => { const s = fresh(to); try { return [new s.E().gx, s.log.join(",")] } catch (e) { return [e.name, s.log.join(",")] } });
  t("static " + to, () => { const s = fresh(to); s.target = s.E; try { return [s.E.st(), s.log.join(",")] } catch (e) { return [e.name, s.log.join(",")] } });
  t("static call " + to, () => { const s = fresh(to); s.target = s.E; try { return [s.E.stcall(), s.log.join(",")] } catch (e) { return [e.name, s.log.join(",")] } });
  t("field " + to, () => { const s = fresh(to); s.target = s.F.prototype; try { return [new s.F().y, s.log.join(",")] } catch (e) { return [e.name, s.log.join(",")] } });
  t("object literal " + to, () => { const s = fresh(to); s.target = s.lit; try { return [s.lit.f(), s.log.join(",")] } catch (e) { return [e.name, s.log.join(",")] } });
}
t("before super()", () => {
  const log = [];
  class A {}
  class D extends A { constructor() { try { super[(log.push("k"), "x")] } catch (e) { log.push(e.name) } super() } }
  new D();
  return log.join(",");
});
t("eval in method", () => {
  class A {} class B {} A.prototype.x = "A"; B.prototype.x = "B";
  class D extends A { f() { return eval('super[(Object.setPrototypeOf(D.prototype, B.prototype), "x")]') } }
  return new D().f();
});
out.join("\n")
