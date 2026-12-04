// Copyright (c) 2026 The liustack/beastjs Authors.
// SPDX-License-Identifier: MIT
// Use of this source code is governed by the MIT license in LICENSE at the
// root of this repository.

package tifa

import (
	"crypto/rand"
	"encoding/base64"
	"errors"

	"github.com/liustack/beastjs"
)

// registerRandom defines __tifa_random_bytes__(n), n bytes of crypto/rand in base64, n an integer
// from 0 to 65536. The bytes are read on each call, including calls made while the bundle loads:
// there is no pool of random bytes to keep per VM or to reuse between renders by mistake. Moved
// here from internal/ssr/random.go of tifa.
func registerRandom(vm *beastjs.VM) error {
	return vm.SetGlobal("__tifa_random_bytes__", func(n int) (string, error) {
		if n < 0 || n > 65536 {
			return "", errors.New("random byte length must be an integer from 0 to 65536")
		}
		buf := make([]byte, n)
		if _, err := rand.Read(buf); err != nil {
			return "", err
		}
		return base64.StdEncoding.EncodeToString(buf), nil
	})
}
