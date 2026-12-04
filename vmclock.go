// Copyright (c) 2026 The liustack/beastjs Authors.
// SPDX-License-Identifier: MIT
// Use of this source code is governed by the MIT license in LICENSE at the
// root of this repository.

package beastjs

import (
	"time"
)

// SetClock sets the wall clock of m, as [Options.Clock] does: Date.now(),
// new Date(), Date(), Intl's current time and Temporal.Now read now. nil is
// [time.Now]. Set it between calls, not from a Go function that javascript
// called. now must not block, and if several VMs share it, it must be safe
// for concurrent calls. It does not affect performance.now(), the timeout,
// Atomics.wait or the random seed.
func (m *VM) SetClock(now func() time.Time) {
	defer m.unclaim(m.hold())
	m.setClock(now)
}

// Now reads the wall clock of m (see [VM.SetClock]) to the nanosecond. Date
// and Intl see whole milliseconds of it, and Temporal the nanoseconds.
func (m *VM) Now() time.Time {
	defer m.unclaim(m.hold())
	return m.now()
}
