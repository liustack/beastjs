// Copyright (c) 2026 The liustack/beastjs Authors.
// SPDX-License-Identifier: MIT
// Use of this source code is governed by the MIT license in LICENSE at the
// root of this repository.

package fmt // import "github.com/liustack/beastjs/fmt"

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/liustack/beastjs"
)

func TestMain(m *testing.M) {
	os.Exit(m.Run())
}

func ExampleRegister_printf() {
	vm, err := beastjs.NewVM(nil)
	if err != nil {
		panic(err)
	}

	defer vm.Close()

	g := vm.GlobalObject()

	defer g.Free()

	if err := Register(g); err != nil {
		panic(err)
	}

	v, err := vm.Eval(context.Background(), `fmt.printf('Math.PI=%v\n', Math.PI)`)
	if err != nil {
		panic(err)
	}

	fmt.Print(v)
	// Output:
	// Math.PI=3.141592653589793
	// 26
}

func ExampleRegister_sprint() {
	vm, err := beastjs.NewVM(nil)
	if err != nil {
		panic(err)
	}

	defer vm.Close()

	g := vm.GlobalObject()

	defer g.Free()

	if err := Register(g); err != nil {
		panic(err)
	}

	v, err := vm.Eval(context.Background(), `fmt.sprint([2*21, 'foo', {bar: Math.exp(1)}])`)
	if err != nil {
		panic(err)
	}

	fmt.Print(v)
	// Output:
	// [42,"foo",{"bar":2.718281828459045}]
}

// Register of a Value of no VM, such as the zero Value, is an error, where it
// panicked.
func TestRegisterNoVM(t *testing.T) {
	err := Register(beastjs.Value{})
	if err == nil || !strings.Contains(err.Error(), "no VM") {
		t.Fatalf("Register(Value{}): %v", err)
	}
}
