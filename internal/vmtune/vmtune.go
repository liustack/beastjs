// Copyright (c) 2026 The liustack/beastjs Authors.
// SPDX-License-Identifier: MIT
// Use of this source code is governed by the MIT license in LICENSE at the
// root of this repository.

// Package vmtune lets the programs of this module that raise or lower the
// memory limit of a VM while it runs (internal/stress and the tests of
// package fmt) do it, and count the jobs a VM has queued (internal/stress).
// The API of package beastjs has neither: [beastjs.Options] sets the limit
// when the VM is made, and a program that needs another limit makes another
// VM. Package beastjs sets the function at
// initialization. It takes the *beastjs.VM as an any, as this package cannot
// import package beastjs, which imports it.
package vmtune // import "github.com/liustack/beastjs/internal/vmtune"

// MemoryLimit sets the most memory vm may take, in bytes. A limit below
// 128 KiB, and 0, count as 128 KiB. ^uintptr(0) is none.
var MemoryLimit func(vm any, limit uintptr)

// PendingJobs runs the jobs queued in vm, as VM.RunUntilIdle does but
// applying no result of an async Go function and waiting for none, and
// returns how many ran. A check that a stop left no job calls it.
var PendingJobs func(vm any) (n int, err error)
