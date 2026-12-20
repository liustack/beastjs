---
summary: 'Which Go versions beastjs builds with, why a new Go minor release stops the build until checked, how to build anyway with beastjs_anygo, and how to see that a release supports it'
description: 'Find out which Go versions beastjs supports, why a new Go minor release stops the build, and how to build on it anyway or update once support is added.'
audience: app
order: 3
read_when:
  - Building beastjs on a new Go release or on a Go release candidate
  - The build stops on a Go version it has not been checked with
  - Asking which Go versions beastjs supports
---

# Go versions

`github.com/liustack/beastjs` supports Go 1.26.6 through all Go 1.27 patch releases. Every patch release in that range has been tested, and new patch releases are checked daily. Building needs no cgo and no C compiler: it runs with `CGO_ENABLED=0` and cross-compiles like ordinary Go code.

Patch releases (such as 1.27.5 or 1.27.6) are not blocked and work as soon as Go ships them. Only a new Go minor release (Go 1.28 next, as Go ships two minor releases a year in February and August) stops the build until it has been checked. Checking starts during Go's RC phase, and a beastjs patch release adds support within 1 to 2 days of the final Go release.

## Why new minor releases are gated

The engine is QuickJS in C compiled to Go assembly by LLVM and checked into the repository. That assembly relies on how Go starts a function (stack checks) and how it handles faults. Those details are outside the Go 1 compatibility promise, so a new minor release can change them quietly. If an unchecked Go version were allowed to build, a change there could cause runtime errors instead of a compile-time error. Stopping the build tells you clearly that the new Go version has not been checked yet, rather than running with that risk. Once the checks pass, a patch release lifts the gate.

Other Go code ships assembly too: `go-quickjs` does, and so do the `crypto` and `math` packages of Go's own standard library.

## If you cannot wait

To test on a Go RC or build on a new minor release before the beastjs patch release is out, pass `-tags beastjs_anygo`:

```sh
go build -tags beastjs_anygo ./...
```

This skips the Go version check at your own risk.

## Checking whether a new Go release is supported

Look at [CHANGELOG.md](../../CHANGELOG.md) or the [GitHub releases](https://github.com/liustack/beastjs/releases) for the patch release that adds support for the new Go minor version, then update beastjs:

```sh
go get github.com/liustack/beastjs@latest
```

