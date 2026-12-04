// Copyright (c) 2026 The liustack/beastjs Authors.
// SPDX-License-Identifier: MIT
// Use of this source code is governed by the MIT license in LICENSE at the
// root of this repository.

// Package tifahook lets package tifa make the functions of the engine, written
// in C, that do the work of hot functions of React and emotion. They are
// worth something only to the bundles tifa builds, which call them, so the
// API of package beastjs does not have them. Package beastjs sets the
// functions at initialization. They take the *beastjs.VM as an any, and
// Murmur2 returns a beastjs.Value as an any, as this package cannot import
// package beastjs, which imports it.
package tifahook // import "github.com/liustack/beastjs/internal/tifahook"

var (
	// EscapeText defines the global function name of vm that escapes text
	// for HTML as React DOM's string renderer does (escape.go of package
	// beastjs).
	EscapeText func(vm any, name string) error
	// CopyProps defines the global function name of vm that copies the keys
	// of a config into props as React's createElement does (copyprops.go).
	CopyProps func(vm any, name string) error
	// StartTag and EndTag define the global functions name of vm that write
	// a start tag and give an end tag as React DOM's server renderer does
	// (tags.go).
	StartTag func(vm any, name string) error
	EndTag   func(vm any, name string) error
	// Murmur2 returns a new function of vm that hashes a string as
	// @emotion/hash does (murmur2.go), a beastjs.Value the caller frees.
	Murmur2 func(vm any) (any, error)
)
