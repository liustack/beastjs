// Copyright (c) 2026 The liustack/beastjs Authors.
// SPDX-License-Identifier: MIT
// Use of this source code is governed by the MIT license in LICENSE at the
// root of this repository.
const out = [], print = (...a) => out.push(a.join(" "))
// A class is strict code, but the token after its "}" belongs to the code
// around it: outside strict code a name such as static, yield, let or
// implements, a legacy octal number or an octal escape may follow it on the
// next line, after an automatic semicolon. Each line is what Node 24 prints.
function t(name, src) {
  let r;
  try { r = (0, eval)(src); r = JSON.stringify(r); } catch (e) { r = e.name; }
  print(name, r);
}
t("expression static", "var static = 1; var x = class {}\nstatic");
t("expression yield", "var yield = 2; var x = class {}\nyield");
t("expression let", "var let = 3; var x = class {}\nlet");
t("expression implements", "var implements = 4; var x = class {}\nimplements");
t("expression octal", "var x = class {}\n010");
t("expression 08", "var x = class {}\n08");
t("expression octal escape", "var x = class {}\n'\\101'");
t("declaration yield", "class A {}\nyield = 5; yield");
t("declaration let", "var let = 6; class B {}\nlet");
t("declaration octal", "class C {}\n011");
t("in generator", "(function* () { var x = class {}\nyield 7 })().next().value");
t("arrow body", "var f = () => class {}\nvar yield = 8; yield");
t("member after", "var x = class { static y = 9 }\n.y; x");
t("strict function", "(function () { 'use strict'; var x = class {}\nreturn 010 })()");
t("strict after", "'use strict'; var x = class {}\nyield");
t("class body still strict", "var x = class { m() { return 010 } }; 'accepted'");
t("heritage still strict", "var x = class extends (010, Object) {}; 'accepted'");
out.join("\n")
