// Copyright (c) 2026 The liustack/beastjs Authors.
// SPDX-License-Identifier: MIT
// Use of this source code is governed by the MIT license in LICENSE at the
// root of this repository.

package hostmem

import (
	"errors"

	"golang.org/x/sys/unix"
)

// CanRemap tells whether Remap can resize a chunk: darwin has no mremap.
const CanRemap = false

const stackFlags = 0

// noHugePages does nothing: darwin maps huge pages only when asked for them.
func noHugePages(addr, size uintptr) error { return nil }

// releaseAdvice lets the system take the pages when it needs memory, with
// nothing to do before they are used again. Until then they stay counted in
// the memory of the process. MADV_FREE_REUSABLE would stop counting them at
// once, but needs MADV_FREE_REUSE before the engine touches them again, which
// the engine cannot tell the host.
const releaseAdvice = unix.MADV_FREE

func osRemap(addr, size, newSize uintptr) (uintptr, error) {
	return 0, errors.ErrUnsupported
}

// osCanRelease is false for an amd64 process that Rosetta runs. On macOS
// 27.3, madvise(MADV_FREE) in such a process, which sees pages of 4 KiB over
// the 16 KiB pages of the machine, also drops memory outside the range it is
// given once the system needs memory: a word written next to a freed range,
// or written to a page of it after the call, reads as zero later. Ranges
// aligned to 16 KiB lose it too, so no rounding avoids it, and it showed as
// engine aborts and faults in VMs whose free pages had been handed back.
// MADV_FREE_REUSABLE with MADV_FREE_REUSE, which the Go runtime uses, does not
// lose memory, but the engine cannot tell the host before it touches a page
// again. So under Rosetta, on every macOS, no page is handed back.
func osCanRelease() bool {
	n, err := unix.SysctlUint32("sysctl.proc_translated")
	return err != nil || n != 1
}
