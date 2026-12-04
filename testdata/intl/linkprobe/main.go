// Copyright (c) 2026 The liustack/beastjs Authors.
// SPDX-License-Identifier: MIT
// Use of this source code is governed by the MIT license in LICENSE at the
// root of this repository.

// Command linkprobe uses every part of Intl and Temporal, and URL, for
// TestLinkedData to look at which of go-intl's packs it links.
package main

import (
	"context"

	"github.com/liustack/beastjs"
)

func main() {
	vm, err := beastjs.NewVM(nil)
	if err != nil {
		panic(err)
	}
	defer vm.Close()
	if _, err := vm.Eval(context.Background(), `[
		new Date(0).toLocaleString('de', {timeZone: 'Europe/Berlin', timeZoneName: 'long'}),
		new Intl.NumberFormat('ja', {style: 'currency', currency: 'JPY'}).format(1),
		new Intl.PluralRules('ar').select(3),
		new Intl.Collator('de').compare('a', 'b'),
		[...new Intl.Segmenter('ja', {granularity: 'word'}).segment('今日は')].length,
		new Intl.RelativeTimeFormat('fr').format(-1, 'day'),
		new Intl.ListFormat('es').format(['a', 'b']),
		new Intl.DisplayNames('zh', {type: 'region'}).of('US'),
		new Intl.DurationFormat('en').format({hours: 1}),
		new Intl.Locale('en-US').getTimeZones(),
		Intl.supportedValuesOf('timeZone').length,
		'i'.toLocaleUpperCase('tr'),
		Temporal.Now.zonedDateTimeISO('Europe/Paris').toString(),
		new URL('http://Bücher.example/').host,
	].join()`, beastjs.EvalGlobal); err != nil {
		panic(err)
	}
}
