---
summary: 'beastjs 支持哪些 Go 版本，为什么 Go 的新小版本在核对完成前会挡住构建，怎样用 beastjs_anygo 先行构建，以及怎么知道某个版本已受支持'
description: '了解 beastjs 支持哪些 Go 版本，为什么 Go 的新小版本会挡住构建，以及怎样先行构建或在支持后更新。'
audience: app
order: 1
translatedFrom: 017f1c4daf1c
read_when:
  - 在新的 Go 版本或 Go 候选版本上构建 beastjs
  - 构建因为 Go 版本还没核对而停下
  - 想知道 beastjs 支持哪些 Go 版本
---

# Go 版本 {#go-versions}

`github.com/liustack/beastjs` 支持 Go 1.26.6 到 Go 1.27 的所有补丁版本。这个范围内的每个补丁版本都实际跑过测试，新的补丁版本每天核对。构建不需要 cgo，也不用 C 编译器，`CGO_ENABLED=0` 就能编译，和普通 Go 代码一样交叉编译。

补丁版本（如 1.27.5、1.27.6）不会挡，Go 一发布就能用。挡的只是 Go 的新小版本（下一个是 Go 1.28，Go 每年 2 月和 8 月各发一个小版本），在核对完成前会挡住构建。新的 Go 小版本在 RC（候选版）阶段就开始核对，正式发布后 1 到 2 天内会发一个 beastjs 补丁版放开支持。

## 为什么会挡新小版本 {#why-new-minor-releases-are-gated}

引擎是 QuickJS 的 C 代码，由 LLVM 编译成 Go 汇编后提交进仓库。这部分汇编依赖 Go 怎么开始一个函数（栈检查）以及出错时怎么处理，这些细节不在 Go 1 兼容承诺里，新小版本可能悄悄改动。如果不经核对直接放行，这里一旦有变化，最坏情况是编译通过却在运行时出错。编译时直接停下，可以明确告诉你这个 Go 版本还没核对，而不是带着风险跑起来。核对通过后，发一个补丁版就能放开。

别的 Go 代码也带汇编：`go-quickjs` 带，Go 标准库自己的 `crypto` 和 `math` 里也有。

## 着急构建怎么办 {#if-you-cannot-wait}

如果你想提前在 Go RC 上试跑，或者在 beastjs 发补丁版之前就用新的 Go 小版本构建，可以加上 `-tags beastjs_anygo`：

```sh
go build -tags beastjs_anygo ./...
```

这会跳过 Go 版本检查，风险自担。

## 怎么知道新版 Go 已经支持 {#checking-whether-a-new-go-release-is-supported}

查看 [CHANGELOG.md](../../CHANGELOG.md) 或 [GitHub Releases](https://github.com/liustack/beastjs/releases)，看到对应新小版本的支持记录后，更新 beastjs 即可：

```sh
go get github.com/liustack/beastjs@latest
```

