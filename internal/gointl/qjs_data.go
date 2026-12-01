// Copyright (c) 2026 The liustack/beastjs Authors.
// SPDX-License-Identifier: MIT
// Use of this source code is governed by the MIT license in LICENSE at the
// root of this repository.

package intl

import _ "embed"

// The packs, which internal/qjspack/gen writes (data.sh pack). The
// display names and the CJK dictionary are packs of their own, which the
// build tags beastjs_intl_nonames and beastjs_intl_nocjdict leave out. The
// time zones and calendar tables the temporal package reads are one too, so
// that a binary that reads only those (EmbeddedTemporalSource) links only
// tz.bin, and so are the normalization tables, which a binary that only
// normalizes (NewNormalizer), as package url does for IDNA, links alone.

//go:embed qjsdata/core.bin
var qjsCore string

//go:embed qjsdata/tz.bin
var qjsTZ string

//go:embed qjsdata/norm.bin
var qjsNorm string
