// Copyright (c) 2026 The liustack/beastjs Authors.
// SPDX-License-Identifier: MIT
// Use of this source code is governed by the MIT license in LICENSE at the
// root of this repository.

//go:build beastjs_nointl

package beastjs

import "errors"

// A build with the tag beastjs_nointl leaves Intl and Temporal, their code
// and their data, out of the binary. Its VMs have URL, URLSearchParams,
// TextEncoder and TextDecoder, and no Intl and no Temporal: the methods of the
// engine that take a locale throw a TypeError that names the tag when a call
// gives one (JS_LOCALE_ARGS_REFUSE, which newBareVM sets).

// intlVM is empty: there is no time zone to keep.
type intlVM struct{}

// setTimeZone sets the default time zone of m, of Intl and Temporal, which a
// build with the tag beastjs_nointl does not have: it returns an error.
func (m *VM) setTimeZone(name string) error {
	return errors.New("beastjs: setTimeZone in a build with the tag beastjs_nointl, which has no Intl and no Temporal")
}

// installIntl puts nothing on m.
func (m *VM) installIntl(Value) error { return nil }

// checkTimeZone returns the error of any Options.TimeZone but "": a build
// with the tag beastjs_nointl has no zone to set.
func checkTimeZone(name string) error {
	if name != "" {
		return errors.New("beastjs: Options.TimeZone in a build with the tag beastjs_nointl, which has no Intl and no Temporal: leave it empty")
	}
	return nil
}
