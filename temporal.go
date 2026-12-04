// Copyright (c) 2026 The liustack/beastjs Authors.
// SPDX-License-Identifier: MIT
// Use of this source code is governed by the MIT license in LICENSE at the
// root of this repository.

//go:build !beastjs_nointl

package beastjs

// Temporal, the ECMAScript date and time API, which NewVM gives every VM:
// Temporal.Now, Instant, ZonedDateTime, PlainDate, PlainTime, PlainDateTime,
// PlainYearMonth, PlainMonthDay and Duration with every method V8 ships, the
// calendars of ECMA-402 and the IANA time zones, and
// Date.prototype.toTemporalInstant. The computing is go-intl's temporal
// package (internal/gointl/temporal), a Go port of temporal_rs, the library
// V8 builds Temporal on. The javascript half, temporal.js, reads arguments,
// options and property bags in the order V8 reads them, with its conversions
// and its error messages, and keeps the internal slots of each object in a
// private field no page can reach.
//
// Temporal.Now reads VM.Now, the clock of VM.SetClock. Its timeZoneId() is
// the VM's default time zone (Options.TimeZone), ECMA-402's DefaultTimeZone,
// and the Now methods called without a zone use it too. The engine's Date
// does not follow it: its local time is UTC in every VM.
//
// The zone and calendar data is go-intl's, built into the binary: ICU's
// zoneinfo64 from ICU's time zone update for tz 2026e and ICU's calendar
// data, the 92 KB pack of it that Temporal reads. The host's zoneinfo is
// never read. ZonedDateTime.toLocaleString honors Temporal's offset even if
// the zone data used for formatting ever differs, naming that offset
// instead.
//
// The toLocaleString of the date types use the same type-specific formats as
// Intl.DateTimeFormat (intl_temporal.go). Plain values ignore timeZone, an
// Instant uses the formatter's zone, and ZonedDateTime uses its own zone.
// DateTimeFormat itself rejects ZonedDateTime. Duration.toLocaleString uses
// Intl.DurationFormat. Both read private slots and captured built-ins, not
// properties a page can replace.
//
// NewVM puts a stand-in for the global Temporal and for
// Date.prototype.toTemporalInstant on the VM (temporal_stub.js). The rest is
// installed the first time a page reads Temporal or calls toTemporalInstant.

import (
	"context"
	_ "embed"
	"sync"
	"sync/atomic"
)

//go:embed temporal.js
var temporalShim string

//go:embed temporal_stub.js
var temporalStub string

var (
	// The two scripts, each compiled once per process and loaded into every
	// VM from one copy (builtinScript).
	temporalShimScript = builtinScript{Src: &temporalShim}
	temporalStubScript = builtinScript{Src: &temporalStub}

	// temporalShimInstalls counts the VMs the shim has been installed on, for the
	// tests.
	temporalShimInstalls atomic.Int64
)

// temporalInstalling holds the VMs an install is running on.
var temporalInstalling sync.Map

// temporalInstallBuiltin installs the shim: it evaluates temporal.js, a function of
// the built-ins temporal_stub.js took, the names of the operations, the
// bridge and what toLocaleString needs of Intl, and returns what calling it
// returns, the objects temporal_stub.js then puts in place. temporal.js also
// gets the default zone of the VM, which is fixed from then on.
var temporalInstallBuiltin = NewBuiltin("install", 2, func(a Args) (Value, error) {
	vm := a.VM()
	if _, busy := temporalInstalling.LoadOrStore(vm, true); busy {
		return Value{}, &Error{Name: "Error", Message: "temporal: used while being installed"}
	}

	defer temporalInstalling.Delete(vm)

	temporalShimInstalls.Add(1)
	f, err := temporalShimScript.Load(vm)
	if err != nil {
		return Value{}, err
	}

	defer f.Free()

	b, err := vm.NewBuiltinFunction(temporalBridge)
	if err != nil {
		return Value{}, err
	}

	defer b.Free()

	format, err := vm.NewBuiltinFunction(temporalFormatBuiltin)
	if err != nil {
		return Value{}, err
	}

	defer format.Free()

	resolveDuration, err := vm.NewBuiltinFunction(durationResolveBuiltin)
	if err != nil {
		return Value{}, err
	}
	defer resolveDuration.Free()
	formatDuration, err := vm.NewBuiltinFunction(durationFormatBuiltin)
	if err != nil {
		return Value{}, err
	}
	defer formatDuration.Free()
	return f.CallValue(context.Background(), UndefinedValue, a.Value(0), opNames, b, dateTimeOptionsJSON, format, vm.intlZone(),
		durationOptionsJSON, resolveDuration, formatDuration, a.Value(1))
})
