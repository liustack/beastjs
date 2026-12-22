<h1 align="center"><img src="assets/brand/beastjs-banner.png" alt="liustack/beastjs"></h1>

<p align="center"><b>The fastest pure Go JavaScript engine for rendering React.</b></p>

<p align="center">
  <a href="./README.zh-CN.md">简体中文</a> ·
  <a href="#how-fast">How fast</a> ·
  <a href="docs/reference/api.md">API</a> ·
  <a href="docs/reference/benchmarks.md">Benchmarks</a> ·
  <a href="CHANGELOG.md">Changelog</a>
</p>

<p align="center">
  <a href="https://x.com/liustack"><img src="https://img.shields.io/badge/follow-%40liustack-black?style=flat-square&logo=x&logoColor=white" alt="Follow @liustack on X"></a>
  <a href="https://pkg.go.dev/github.com/liustack/beastjs"><img src="https://img.shields.io/badge/go.dev-reference-007d9c?style=flat-square&logo=go&logoColor=white" alt="Go reference"></a>
  <a href="go.mod"><img src="https://img.shields.io/github/go-mod/go-version/liustack/beastjs?style=flat-square" alt="Go version"></a>
  <img src="https://img.shields.io/badge/CGO-off-success?style=flat-square" alt="CGO off">
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-blue?style=flat-square" alt="License"></a>
  <img src="https://img.shields.io/badge/Not%20backed%20by-Y%20Combinator-FF6600?style=flat-square&logo=ycombinator&logoColor=white" alt="Not backed by Y Combinator">
  <img src="https://img.shields.io/badge/users-unknown-lightgrey?style=flat-square" alt="Users unknown">
</p>

Your Go server renders React pages itself, faster than C QuickJS on the same code, in one static binary with no cgo and no Node process beside it.

It is for Go programs that need to run JavaScript, such as rendering React on the server. The engine runs ES2023 with modules, async generators, proxies, BigInt, and `Intl` in every Chromium locale and `Temporal`, both built in. It is built for [tifa](https://github.com/liustack/tifa), a Go framework for React pages.

It is an engine, not Node: there is no `require`, `fs` or `process`. Code from npm runs unchanged once it is bundled as for a browser, as React is.

## How fast

CPU time of one render of the server bundles of tifa's apps, on one core, as a multiple of liustack/beastjs (lower is faster):

| Engine | Pure Go | React bench pages | MUI pages | Shop pages |
| :-- | :-: | --: | --: | --: |
| **liustack/beastjs** | yes | **1.00** | **1.00** | **1.00** |
| liustack/beastjs, on polyfills | yes | 1.03 | 1.71 | 1.62 |
| moejs | yes | 1.52 | 1.52 | 1.99 |
| go-quickjs | yes | 2.31 | 2.12 | 3.11 |
| C QuickJS 2026-06-04 | no, C | 2.06 | 3.63 | 2.59 |
| Hermes V1 | no, C++ | 1.08 | 1.90 | 1.86 |
| Node 26 `--jitless` | no, C++ | 0.99 | 1.11 | 0.90 |

Measured on v0.32.0 (the engine of v0.33.0, under the module path of then) on a GCP t2d-standard-4 (AMD EPYC 7B13), Go 1.27.4. The comparison is among interpreters: go-quickjs runs with its JIT off, as it comes, Hermes runs `hermesc -O` bytecode and Node runs with `--jitless`. Every engine runs as it comes, on its own `Intl` where it has one and on the FormatJS polyfill where it has none (C QuickJS and Hermes). The second row is liustack/beastjs without its built-in `Intl`, `URL` and `Temporal`, on the same polyfills as C QuickJS and Hermes: it shows how much of the lead on the MUI and shop pages comes from the interpreter and how much from `Intl` written in Go. The bench pages need no `Intl`, so that column is the same JavaScript on every engine.

It is not the fastest on everything: on the V8 benchmark suite go-quickjs and Node score higher, and Hermes about the same.

| Engine | Pure Go | V8 suite score |
| :-- | :-: | --: |
| go-quickjs | yes | 2308 |
| Node 26 `--jitless` | no, C++ | 2240 |
| **liustack/beastjs** | yes | **2160** |
| Hermes V1 | no, C++ | 2096 |
| moejs | yes | 1816 |
| C QuickJS 2026-06-04 | no, C | 1172 |

It scores 1.85 times C QuickJS and 1.20 times moejs, and is ahead of each of them in every round. go-quickjs scores 1.07 times as much as it does, and leads on the RegExp, NavierStokes, Crypto and DeltaBlue benchmarks.

[docs/reference/benchmarks.md](docs/reference/benchmarks.md) has both tables in full, what each engine was given to run, and how to run it all again.

## Install

```sh
go get github.com/liustack/beastjs
```

Supports Go 1.26.6 through all Go 1.27 patch releases, with every patch release tested and new patches checked daily. No cgo and no C compiler: it builds with `CGO_ENABLED=0` and cross-compiles like ordinary Go code.

Patch releases (such as 1.27.5 or 1.27.6) work as soon as they come out. Only a new Go minor release (Go 1.28 next, released twice a year in February and August) stops the build until checked. Checking starts at RC, and a patch release adding support follows within 1 to 2 days of Go's release. If you need to build before then, `-tags beastjs_anygo` builds anyway (at your own risk). See [Go versions](docs/start/go-versions.md#go-versions) for why and how updates work.

## Platforms

linux, darwin (macOS), and windows, on amd64 and arm64 (6 targets). A build for any other target stops at compile time and lists the supported targets.

## A first VM

```go
package main

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/liustack/beastjs"
)

func main() {
	vm, err := beastjs.NewVM(nil)
	if err != nil {
		panic(err)
	}
	defer vm.Close()

	ctx := context.Background()
	v, err := vm.Eval(ctx, `new Date(0).toLocaleString('zh-CN', {timeZone: 'Asia/Shanghai'})`)
	fmt.Println(v, err) // 1970/1/1 08:00:00 <nil>

	// A call ends with its ctx, or after 10 s or at 128 MiB: Options.Timeout and Options.MemoryLimit change those.
	ctx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	_, err = vm.Eval(ctx, `try { for (;;) {} } catch (e) { 'caught' }`)
	if errors.Is(err, context.DeadlineExceeded) {
		fmt.Println("timed out, and no catch saw it")
	}
}
```

A VM runs one call at a time: give each goroutine its own, or keep a pool. A call from a second goroutine while one runs panics with a message that says so. Every VM has `Intl`, `Temporal`, `URL`, `URLSearchParams`, `TextEncoder` and `TextDecoder` (UTF-8), made the first time a script uses them. They use embedded tz 2026e, so they need no host zoneinfo, and the tag `beastjs_nointl` leaves `Intl` and `Temporal` out of the binary.

Beyond `Eval` and `Call`, the API has Go functions that JavaScript calls as built-ins, control of the GC and the memory of a VM, a clock per VM, `Temporal`, and parts of React's server renderer written in C. [docs/reference/api.md](docs/reference/api.md) lists them, and [pkg.go.dev](https://pkg.go.dev/github.com/liustack/beastjs) documents each.

## What changes for you

- **A limit ends the call.** A new VM stops a call after 10 seconds or at 128 MiB unless you set other limits. A script that runs past its eval timeout or its memory limit stops there, whatever it catches: no `catch`, `finally`, promise handler or Go function of the page gets to run on. `*Error` says whether it was a timeout or memory. A panic in a Go function you gave the VM comes back to your Go code, and a VM that ran out of memory still closes without a leak.
- **The same page on every machine.** A script's local time is UTC in every VM, without setting `TZ` for the whole process. `Intl` formats in every locale Chromium has, compared with Chromium 156 on about 75,000 expressions. A build with the tag `beastjs_nointl` throws a `TypeError` for a locale or options, rather than ignore them and answer in its own format.
- **Strings arrive whole.** A Go string from JavaScript is always valid UTF-8, and a Go string with invalid bytes reads in JavaScript as Go itself decodes it.
- **Faster than C, without C.** It renders faster than C QuickJS on the same pages, even though it runs as Go assembly (see [the table above](#how-fast)). Several VMs on several cores do not wait on one lock.

## Why you can trust it

- **Every change can be traced.** `engine/` started from Bellard's QuickJS at one pinned commit, and every change since is written down. LLVM compiles it to Go assembly that is checked in, so building needs no C compiler, and `make check-gen` fails when the checked-in files are not what the generator makes from `engine/` ([how to check](docs/internals/testing.md#generate-and-check)).
- **The generator refuses what it has not checked.** It stops on an instruction, a call or a stack frame it has no rule for, and checks the linked code of a test binary, so a change of the C or of Go itself that breaks the engine shows up as a failed build or test, not as a wrong answer.
- **Every change is written down.** [docs/internals/changes](docs/internals/changes/README.md) gives each change with why it is safe, what it costs in memory, what it gains on which machine, and its tests.
- **The tests are upstream's and more.** test262 gives 23 known failures, 34 fewer than before the fixes, those taken from upstream QuickJS and our own, and the same ones from run to run. On top come the recorded outputs of the engine, checks in C under AddressSanitizer and UndefinedBehaviorSanitizer, and the Go tests of the API.
- **Someone depends on it.** It is kept for [tifa](https://github.com/liustack/tifa), a Go framework that renders React pages in it, and each release is measured on tifa's pages before tifa takes it.

## Documentation

| Doc | Read it when |
| :-- | :-- |
| [Overview](docs/start/overview.md) | You are new to beastjs and want to know what it is, what a first program looks like and which doc to read first |
| [Run JavaScript in Go](docs/start/run-javascript-in-go.md) | You are new to the module and want to run your first script |
| [Pass values between Go and JavaScript](docs/guides/passing-values.md) | You pass structs, maps, numbers or strings across, or keep a JavaScript object in Go |
| [Call Go functions from JavaScript](docs/guides/calling-go-from-javascript.md) | A script has to call Go, or needs a `console` |
| [Set a timeout and a memory limit for JavaScript in Go](docs/guides/timeouts-and-memory-limits.md) | A script may loop or eat memory and the program must not hang |
| [Read JavaScript errors and stack traces in Go](docs/guides/errors-and-stack-traces.md) | You want the name, message and stack of an exception in Go |
| [Run promises and async/await in Go](docs/guides/promises-and-async.md) | A `then` never runs, or a library wants `setTimeout` |
| [Run npm packages in Go](docs/guides/npm-packages-and-modules.md) | You want to run a package from npm, or a bundle fails with a ReferenceError |
| [Run JavaScript on many goroutines with a VM pool](docs/guides/many-vms-and-pools.md) | You call JavaScript from many goroutines, or want to compile a bundle once |
| [Run untrusted JavaScript safely in Go](docs/guides/untrusted-javascript.md) | Users or plugins write the scripts you run |
| [Render React to HTML in Go](docs/guides/render-react.md) | You render React pages on a Go server |
| [API](docs/reference/api.md) | You want to find the Go function that does a job |
| [What is built in and what is left out](docs/reference/built-in.md) | A script fails with `is not defined`, or you want to know what a VM has |
| [Changes](docs/internals/changes/README.md) | You want to know why each change to the engine is safe, what it costs and what it gains |
| [Performance](docs/internals/performance.md) | You want to know how fast each release renders, or what was tried |
| [Benchmarks](docs/reference/benchmarks.md) | You want to know how this engine compares with the other pure Go JavaScript engines |
| [Changelog](CHANGELOG.md) | You are upgrading and want to know what changed |
| [Architecture](docs/internals/architecture.md) | You are about to change the code |
| [Testing](docs/internals/testing.md) | You are about to commit, or want to check the engine |
| [Upgrading](docs/internals/upgrading.md) | You are taking a commit of upstream QuickJS, new locale data or a newer Go |
| [Releasing](docs/internals/releasing.md), [Commits](docs/internals/commit.md) | You are making a release or a commit |
| [Moving from modernc.org/quickjs](docs/start/from-modernc.md) | You are moving a program from modernc.org/quickjs |
| [Upstream](docs/internals/upstream.md) | You want to know where the code comes from |

## Where it comes from

The engine is [QuickJS](https://bellard.org/quickjs) by Fabrice Bellard and Charlie Gordon, the release of 2026-06-04. [docs/internals/upstream.md](docs/internals/upstream.md) has the exact version, how new QuickJS commits are taken in, and what to expect when you move from modernc.org/quickjs.

Thanks to Fabrice Bellard and Charlie Gordon for QuickJS, and to Jan Mercl, Dan Kortschak and the other authors of [modernc.org/quickjs](https://gitlab.com/cznic/quickjs) and [modernc.org/libquickjs](https://gitlab.com/cznic/libquickjs). Their work showed that QuickJS can run inside a pure Go program, and it inspired liustack/beastjs.

## Community

Issues are welcome any time: [open one](https://github.com/liustack/beastjs/issues/new/choose). Tell us what you run in it, where it is slow, and what should come next. Follow the liustack WeChat official account, and come find me on X: **[@liustack](https://x.com/liustack)**. What changes in liustack/beastjs and tifa is shared on WeChat and X.

The **liustack** WeChat official account: AI startup opportunities, indie-dev insights, and hands-on AI tooling, delivered as they happen. Scan the QR code in WeChat, or search for "liustack":

<p align="center">
  <img src="https://raw.githubusercontent.com/liustack/beastjs/main/assets/wechat-qrcode.png" width="420" alt="liustack WeChat official account" />
</p>

## Contributing

liustack/beastjs does not accept pull requests. One maintainer reviews and owns every line, on purpose, so the engine stays dependable. Two ways that help:

- **[Open an issue](https://github.com/liustack/beastjs/issues/new/choose).** A wrong answer, a slow render, a limit that did not hold, an unclear doc. Issues are read and decide what gets built next.
- **Fork it.** Your copy is yours to change and publish.

A security problem goes in a private report, as [SECURITY.md](SECURITY.md) says. [CONTRIBUTING.md](CONTRIBUTING.md) has the rest.

## License

liustack/beastjs is under the [MIT license](LICENSE). Code that came from other projects keeps its own license: the C of QuickJS, the TLSF allocator, musl's libc functions, the Go side and the locale data of `Intl` and `Temporal` from go-intl, ICU and Chromium, the URL parser from nlnwa/whatwg-url and a few files of Go. The gopher of the banner is drawn after the Go gopher by Renée French (CC BY 4.0). [NOTICE.md](NOTICE.md) says which license covers which path, and which notices a program that ships this module has to carry.
