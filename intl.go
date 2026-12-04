// Copyright (c) 2026 The liustack/beastjs Authors.
// SPDX-License-Identifier: MIT
// Use of this source code is governed by the MIT license in LICENSE at the
// root of this repository.

//go:build !beastjs_nointl

package beastjs

// Intl, computed in Go on internal/gointl, which NewVM gives every VM: the
// constructors Intl.DateTimeFormat, NumberFormat, PluralRules, Collator,
// Segmenter, RelativeTimeFormat, ListFormat, DisplayNames, DurationFormat and
// Locale, the supportedLocalesOf of each but Locale, Intl.getCanonicalLocales
// and Intl.supportedValuesOf, and the methods that format with a locale in
// place of the engine's: Date.prototype.toLocaleString, toLocaleDateString and
// toLocaleTimeString, Number.prototype.toLocaleString,
// BigInt.prototype.toLocaleString, String.prototype.localeCompare, and
// String.prototype.toLocaleUpperCase and toLocaleLowerCase, which follow the
// case rules of Turkish, Azerbaijani, Lithuanian and Greek. The engine's
// Array.prototype.toLocaleString and %TypedArray%.prototype.toLocaleString
// pass their locales and options on to the toLocaleString of each element,
// as ECMA-402 says (JS_LOCALE_ARGS_PASS).
//
// NewVM puts only stand-ins in place (intl_stub.js). Intl is installed the
// first time a page uses it or one of the methods (intlInstallBuiltin).
//
// The answers of DateTimeFormat, NumberFormat and PluralRules are Chromium
// 156's, checked against what that browser answered for tens of thousands of
// expressions (testdata/intl/chromium). The known differences are elsewhere:
// where Segmenter breaks words, a few names of DisplayNames, the 001 time
// zones, -u-va-posix and unknown -u-rg- regions of Locale, the currencies
// SLE, XCG and ZWG that supportedValuesOf("currency") lists in addition, how
// DurationFormat writes a sum of nanoseconds past 2**63, and the words of
// error messages. Under tz 2026e, three answers for America/Winnipeg differ
// from that browser's older data.
//
// The formatters are shared by all the VMs of the process: a registry keeps
// up to 1024 of them, and an object whose formatter it dropped makes it
// again, from the same arguments, on its next call, with the same results.
// A date formatter is told apart by the pattern it writes with, beside its
// options. docs/internals/changes/time-and-intl.md has the timings.

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
)

// intl.js is the javascript half of Intl, installed on a VM when a page
// first uses Intl or a method it replaces. intl_stub.js puts the stand-ins
// in place that install it.

//go:embed intl.js
var intlShim string

//go:embed intl_stub.js
var intlStub string

var (
	// The two scripts, each compiled once per process and loaded into every
	// VM from one copy (builtinScript).
	intlShimScript = builtinScript{Src: &intlShim}
	intlStubScript = builtinScript{Src: &intlStub}

	// intlShimInstalls counts the installs of intl.js begun, and
	// interruptedInstalls those begun after one on the same VM was cut short,
	// for the tests.
	intlShimInstalls, interruptedInstalls atomic.Int64
)

// intlVM is what a VM keeps for Intl and Temporal: its default time zone,
// "" for UTC, and whether Intl or Temporal took it, after which it is fixed.
type intlVM struct {
	zone      string
	zoneFixed bool
}

// setTimeZone sets the default time zone of m, for [Options.TimeZone]: the one an
// Intl.DateTimeFormat without a timeZone option and the toLocale* methods of
// Date format in, the one resolvedOptions reports, and the one of
// Temporal.Now.timeZoneId() and of the Now methods called without a zone.
// name is an IANA name, such as "Europe/Prague", a link, such as
// "US/Pacific", or an offset, such as "+05:30". "" is "UTC", as in
// [time.LoadLocation]. A new VM is in UTC, whatever the zone of the host.
// The zone data is built in: the host's zoneinfo and the TZ variable are
// never read.
//
// Set it before a script runs: once a script used Intl or Temporal, the
// zone is fixed, and setTimeZone returns an error. Before that it may be
// set any number of times, and the last one counts. An unknown name returns
// an error and changes nothing. In a build with the tag beastjs_nointl,
// which has no Intl and no Temporal, it always returns an error.
//
// The local time of the engine's Date is UTC whatever the zone: getHours,
// toString and the other methods of Date that are not toLocale* do not
// follow it. [VM.SetClock] sets the time that Date, Intl and Temporal.Now
// read.
func (m *VM) setTimeZone(name string) error {
	defer m.unclaim(m.holdOpen())
	if err := m.usable(); err != nil {
		return err
	}
	if name == "" {
		name = "UTC"
	}
	zone, err := resolveTimeZone(name)
	if err != nil {
		return fmt.Errorf("beastjs: unknown time zone %q: give an IANA name, such as \"Europe/Prague\", or an offset, such as \"+05:30\"", name)
	}
	if m.intl.zoneFixed {
		return errors.New("beastjs: setTimeZone after a script used Intl or Temporal on this VM, whose time zone is then fixed: set it before running scripts")
	}
	m.intl.zone = zone
	return nil
}

// intlZone returns the default time zone of m, for Intl and Temporal, which
// call it as they install or format: from then on setTimeZone refuses
// another one.
func (m *VM) intlZone() string {
	m.intl.zoneFixed = true
	if m.intl.zone == "" {
		return "UTC"
	}
	return m.intl.zone
}

// installIntl puts on m, whose global object is global, the stand-ins for
// Intl, the methods it replaces and Temporal, before any code of a page runs.
// They take then the built-ins the code of Intl and Temporal uses, so that a
// page that later changes Array.prototype, JSON or the like changes neither.
func (m *VM) installIntl(global Value) error {
	state, err := sharedState(m)
	if err != nil {
		return err
	}
	defer state.Free()
	if err := installStub(m, global, &intlStubScript, intlInstallBuiltin, state); err != nil {
		return err
	}
	m.jsSetLocaleArgs(localeArgsPass)
	return installStub(m, global, &temporalStubScript, temporalInstallBuiltin, state)
}

// installStub runs the stub script s on m with global as this, and passes it
// the Builtin install and the state Intl and Temporal share.
func installStub(m *VM, global Value, s *builtinScript, install *Builtin, state Value) error {
	f, err := s.Load(m)
	if err != nil {
		return err
	}
	defer f.Free()
	fn, err := m.NewBuiltinFunction(install)
	if err != nil {
		return err
	}
	defer fn.Free()
	_, err = f.Call(context.Background(), global, fn, state)
	return err
}

// A request is what a constructor resolves from: the locales the page asked
// for, and the options intl.js read and converted, only those it was given,
// each a string, a float64 or a bool. Its json is how the registry tells
// formatters apart before they are made.
type request struct {
	Locales []string       `json:"locales"`
	Options map[string]any `json:"options"`

	// vm is the VM of the call, nil in some tests.
	vm *VM
}

// intlInstalling holds the VMs intl.js is being installed on.
var intlInstalling sync.Map // *VM -> bool

// intlInstallBuiltin installs intl.js on the VM of its call, for
// intl_stub.js, which passes the built-ins it took, whether an install of
// this VM was cut short before, and the state the VM shares with Temporal.
// intl.js also gets the default zone of the VM, which is fixed from then on.
// It returns what intl.js returns, which intl_stub.js puts in place of the
// stand-ins.
var intlInstallBuiltin = newCheckedBuiltin("install", 3, func(a Args) (Value, error) {
	vm := a.VM()
	if _, busy := intlInstalling.LoadOrStore(vm, true); busy {
		// intl.js calls no code of the page while it installs, so only a
		// bug gets here.
		return Value{}, &Error{Name: "Error", Message: "intl: Intl was used while it was being installed"}
	}

	defer intlInstalling.Delete(vm)

	if retry, _ := a.Bool(1); retry {
		interruptedInstalls.Add(1)
	}
	intlShimInstalls.Add(1)

	g, err := intlShimScript.Load(vm)
	if err != nil {
		return Value{}, err
	}

	defer g.Free()

	args := make([]any, 0, 4+len(intlBridge))
	args = append(args, a.Value(0), vm.intlZone(), optionLists, a.Value(2))
	for _, b := range intlBridge {
		v, err := vm.NewBuiltinFunction(b)
		if err != nil {
			freeValues(args[4:])
			return Value{}, err
		}
		args = append(args, v)
	}

	defer freeValues(args[4:])

	return g.CallValue(context.Background(), UndefinedValue, args...)
})

// freeValues frees the Values in l.
func freeValues(l []any) {
	for _, v := range l {
		if v, ok := v.(Value); ok {
			v.Free()
		}
	}
}

// checkTimeZone returns the error of an Options.TimeZone that no zone has.
func checkTimeZone(name string) error {
	if name == "" {
		return nil
	}
	if _, err := resolveTimeZone(name); err != nil {
		return fmt.Errorf("beastjs: Options.TimeZone %q is unknown: give an IANA name, such as \"Europe/Prague\", or an offset, such as \"+05:30\"", name)
	}
	return nil
}
