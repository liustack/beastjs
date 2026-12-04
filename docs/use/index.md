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

## Go versions

`github.com/liustack/beastjs` supports Go 1.26.6 through all Go 1.27 patch releases. Every patch release in that range has been tested, and new patch releases are checked daily. Building needs no cgo and no C compiler: it runs with `CGO_ENABLED=0` and cross-compiles like ordinary Go code.

Patch releases (such as 1.27.5 or 1.27.6) are not blocked and work as soon as Go ships them. Only a new Go minor release (Go 1.28 next, as Go ships two minor releases a year in February and August) stops the build until it has been checked. Checking starts during Go's RC phase, and a beastjs patch release adds support within 1 to 2 days of the final Go release.

### Why new minor releases are gated

The engine is QuickJS in C compiled to Go assembly by LLVM and checked into the repository. That assembly relies on how Go starts a function (stack checks) and how it handles faults. Those details are outside the Go 1 compatibility promise, so a new minor release can change them quietly. If an unchecked Go version were allowed to build, a change there could cause runtime errors instead of a compile-time error. Stopping the build tells you clearly that the new Go version has not been checked yet, rather than running with that risk. Once the checks pass, a patch release lifts the gate.

Other Go code ships assembly too: `go-quickjs` does, and so do the `crypto` and `math` packages of Go's own standard library.

### If you cannot wait

To test on a Go RC or build on a new minor release before the beastjs patch release is out, pass `-tags beastjs_anygo`:

```sh
go build -tags beastjs_anygo ./...
```

This skips the Go version check at your own risk.

### Checking whether a new Go release is supported

Look at [CHANGELOG.md](../../CHANGELOG.md) or the [GitHub releases](https://github.com/liustack/beastjs/releases) for the patch release that adds support for the new Go minor version, then update beastjs:

```sh
go get github.com/liustack/beastjs@latest
```

## Strict and sloppy code

The engine is made and tested for strict code and ES modules. tifa's bundles are modules, so all their code is strict, the CommonJS packages bundled into them too. Sloppy code runs as well, as it does in QuickJS. A crash, a memory error, a limit that does not hold, or a wrong result that a real library or bundle runs into is fixed in sloppy code as in strict code.

Where QuickJS differs from the standard only in sloppy code, around `with`, a sloppy direct `eval` and the legacy rules of Annex B, the engine keeps what QuickJS does, unless real code runs into it. Known cases, where Node does what the standard says:

- In a `with` whose object has an `eval` property, `eval(...)` does not get the object as its `this`.
- `(function f() { var f = 6; eval(""); return f })()` returns the function, where Node returns 6.
- A write to a `const` declared in a `with` block, before its declaration, throws a TypeError, where Node throws a ReferenceError.
- Strict code that writes the name of a sloppy function expression does not throw past a `with` or in a function that calls a sloppy direct `eval`, where Node throws a TypeError.
- In sloppy code, the computed keys and the `extends` expression of a class run as sloppy code: a write that fails is silent and a write to an undeclared name makes a global, where Node throws a TypeError or a ReferenceError.

Code made by `new Function` or an indirect `eval` is sloppy unless it starts with `"use strict"`, even when a module makes it. Template engines such as EJS and lodash's `_.template` make such code with `with` in it, and run as they do in QuickJS.
