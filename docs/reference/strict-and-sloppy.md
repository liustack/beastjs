---
summary: 'Where sloppy code runs differently from Node (with, direct eval, Annex B, the keys and extends of a class), and why strict code and modules are what the engine is made and tested for'
description: 'See which behaviours of sloppy code in beastjs differ from Node, such as with and direct eval, and why strict code and modules are the supported path.'
audience: app
order: 2
read_when:
  - A script that is not a module behaves differently from Node around with, direct eval or Annex B
  - Running template engines such as EJS or lodash _.template that generate code with with
  - Reporting a difference from the standard that only shows in sloppy code
---

# Strict mode and sloppy mode in beastjs

The engine is made and tested for strict code and ES modules. tifa's bundles are modules, so all their code is strict, the CommonJS packages bundled into them too. Sloppy code runs as well, as it does in QuickJS. A crash, a memory error, a limit that does not hold, or a wrong result that a real library or bundle runs into is fixed in sloppy code as in strict code.

Where QuickJS differs from the standard only in sloppy code, around `with`, a sloppy direct `eval` and the legacy rules of Annex B, the engine keeps what QuickJS does, unless real code runs into it. Known cases, where Node does what the standard says:

- In a `with` whose object has an `eval` property, `eval(...)` does not get the object as its `this`.
- `(function f() { var f = 6; eval(""); return f })()` returns the function, where Node returns 6.
- A write to a `const` declared in a `with` block, before its declaration, throws a TypeError, where Node throws a ReferenceError.
- Strict code that writes the name of a sloppy function expression does not throw past a `with` or in a function that calls a sloppy direct `eval`, where Node throws a TypeError.
- In sloppy code, the computed keys and the `extends` expression of a class run as sloppy code: a write that fails is silent and a write to an undeclared name makes a global, where Node throws a TypeError or a ReferenceError.

Code made by `new Function` or an indirect `eval` is sloppy unless it starts with `"use strict"`, even when a module makes it. Template engines such as EJS and lodash's `_.template` make such code with `with` in it, and run as they do in QuickJS.
