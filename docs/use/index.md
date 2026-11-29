---
title: Using beastjs
audience: user
order: 1
---

# Using beastjs

English · [简体中文](index.zh-CN.md)

For Go programmers who run JavaScript inside a Go program with `github.com/liustack/beastjs`, and for anyone who runs a script with the `beastjs` command.

- [The Go API beyond Eval and Call](api.md): find the function for calling Go from JavaScript, ending a call, keeping a VM's memory down, setting its clock, and rendering React faster, with the release each one came in.
- [The beastjs command](command.md): run a script on the engine, or show a problem with it, without writing Go.
- [JavaScript engines compared](benchmarks.md): see how fast the engine renders pages and scores on the V8 suite next to the other engines for Go and three native interpreters, and how to run the comparison yourself.
- [Moving from modernc.org/quickjs](from-modernc.md): know what to change in your code and `go.mod`, and which behaviour differs.

## Strict and sloppy code

The engine is made and tested for strict code and ES modules. tifa's bundles are modules, so all their code is strict, the CommonJS packages bundled into them too. Sloppy code runs as well, as it does in QuickJS. A crash, a memory error, a limit that does not hold, or a wrong result that a real library or bundle runs into is fixed in sloppy code as in strict code.

Where QuickJS differs from the standard only in sloppy code, around `with`, a sloppy direct `eval` and the legacy rules of Annex B, the engine keeps what QuickJS does, unless real code runs into it. Known cases, where Node does what the standard says:

- In a `with` whose object has an `eval` property, `eval(...)` does not get the object as its `this`.
- `(function f() { var f = 6; eval(""); return f })()` returns the function, where Node returns 6.
- A write to a `const` declared in a `with` block, before its declaration, throws a TypeError, where Node throws a ReferenceError.
- Strict code that writes the name of a sloppy function expression does not throw past a `with` or in a function that calls a sloppy direct `eval`, where Node throws a TypeError.
- In sloppy code, the computed keys and the `extends` expression of a class run as sloppy code: a write that fails is silent and a write to an undeclared name makes a global, where Node throws a TypeError or a ReferenceError.

Code made by `new Function` or an indirect `eval` is sloppy unless it starts with `"use strict"`, even when a module makes it. Template engines such as EJS and lodash's `_.template` make such code with `with` in it, and run as they do in QuickJS.
