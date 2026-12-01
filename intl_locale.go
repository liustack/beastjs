// Copyright (c) 2026 The liustack/beastjs Authors.
// SPDX-License-Identifier: MIT
// Use of this source code is governed by the MIT license in LICENSE at the
// root of this repository.

//go:build !beastjs_nointl

package beastjs

const defaultLocale = "en-US"

func canonicalLocale(tag string) (string, error) {
	c, err := goCanonicalizer()
	if err != nil {
		return "", err
	}
	l, err := c.Canonicalize(tag)
	if err != nil {
		return "", rangeError("Incorrect locale information provided")
	}
	return l.String(), nil
}
