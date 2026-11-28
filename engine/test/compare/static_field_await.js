// Copyright (c) 2026 The liustack/beastjs Authors.
// SPDX-License-Identifier: MIT
// Use of this source code is governed by the MIT license in LICENSE at the
// root of this repository.
const out = [], print = (...a) => out.push(a.join(" "))
// The initializer of a field takes await as a keyword where the class is: in
// an async function the initializer of a static field may not use await, as a
// name or as an operator, as the static blocks may not. An arrow function in
// an initializer, a computed key and the code after the class are as before.
// Each line is what Node 24 prints.
function t(name, src) {
  let r;
  try { (0, eval)(src); r = "compiles"; } catch (e) { r = e.name; }
  print(name, r);
}
t("static, name", "async function f() { class C { static x = await; } }");
t("static, operator", "async function f() { class C { static x = await 1; } }");
t("static, in async arrow", "async () => { class C { static x = await; } }");
t("static, in async method", "({ async m() { class C { static x = await; } } })");
t("static, member", "async function f() { class C { static x = await.y; } }");
t("static, arrow", "async function f() { class C { static x = () => await; } }");
t("static, async arrow", "async function f() { class C { static x = async () => await 1; } }");
t("static, private", "async function f() { class C { static #x = await; } }");
t("static block", "async function f() { class C { static { await; } } }");
t("computed key", "async function f() { class C { [await 1] = 1 } }");
t("static computed key", "async function f() { class C { static [await 1] = 1 } }");
t("instance, arrow", "async function f() { class C { x = () => await; } }");
t("after the class", "async function f() { class C { static x = 1; } await 1; }");
t("after the class, name", "async function f() { class C { static x = 1; } var await; }");
t("nested class", "async function f() { class C { static x = class { static y = await; }; } }");
t("generator, yield", "function* g() { class C { static x = yield; } }");
t("script, arrow", "class C { static x = () => await; }");
t("script, instance", "class C { x = await; }");
out.join("\n")
