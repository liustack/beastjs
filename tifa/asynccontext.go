// Copyright (c) 2026 The liustack/beastjs Authors.
// SPDX-License-Identifier: MIT
// Use of this source code is governed by the MIT license in LICENSE at the
// root of this repository.

package tifa

import (
	"context"
	"github.com/liustack/beastjs"
)

// The async context of the VM is the object promise jobs carry (see beastjs.AsyncContextBuiltins):
// the AsyncLocalStorage of tifa's host script keeps its stores in it. The host takes the two
// functions from __tifa_async_context__ and removes it before any code of the app runs. Moved
// here from internal/ssr/asynccontext.go of tifa.
const asyncContextHook = `(get, set) => {
  Object.defineProperty(globalThis, '__tifa_async_context__', { value: { get, set }, configurable: true })
}`

func registerAsyncContext(vm *beastjs.VM) error {
	get, set := beastjs.AsyncContextBuiltins()
	_, err := vm.Call(context.Background(), asyncContextHook, get, set)
	return err
}
