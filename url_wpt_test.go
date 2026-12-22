// Copyright (c) 2026 The liustack/beastjs Authors.
// SPDX-License-Identifier: MIT
// Use of this source code is governed by the MIT license in LICENSE at the
// root of this repository.

package beastjs

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// newURLVM returns a VM with URL and URLSearchParams. It has no memory limit and
// no eval timeout, as the tests of long inputs need on a slow machine, and a
// test of a limit sets its own.
func newURLVM(t testing.TB) *VM {
	t.Helper()
	vm, err := NewVM(nil)
	if err != nil {
		t.Fatal(err)
	}
	vm.setMemoryLimit(NoLimit)
	vm.setEvalTimeout(0)
	t.Cleanup(func() { vm.Close() })
	return vm
}

func readFile(t testing.TB, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// knownList reads a list of known failures: one line per test, as the quoted
// "<file> <name>", two spaces and "# " and the reason.
func knownList(t testing.TB, path string) map[string]bool {
	m := map[string]bool{}
	for _, l := range strings.Split(readFile(t, path), "\n") {
		if l == "" || l[0] == '#' {
			continue
		}
		if i := strings.Index(l, `"  # `); i >= 0 {
			l = l[:i+1]
		}
		m[l] = true
	}
	return m
}

// TestURLWPT runs the URL and URLSearchParams tests of web-platform-tests in a
// VM (runWPT).
func TestURLWPT(t *testing.T) {
	data := map[string]string{}
	for _, n := range []string{"urltestdata.json", "urltestdata-javascript-only.json", "setters_tests.json", "IdnaTestV2.json", "IdnaTestV2-removed.json", "toascii.json"} {
		data["resources/"+n] = readFile(t, "internal/whatwgurl/testdata/"+n)
	}
	runWPT(t, "testdata/url", func(t *testing.T, vm *VM, _ string) {
		for k, v := range data {
			if _, err := vm.Eval(bg, "__files["+strconv.Quote(k)+"] = "+strconv.Quote(v)); err != nil {
				t.Fatal(err)
			}
		}
	})
}

// runWPT runs the files of web-platform-tests in dir/wpt, each in a VM of its
// own that setUp readies for the file of that name, as they are, on the few
// functions of testharness.js they use (testdata/url/harness.js). Each test
// passes, but those of dir/known-failures.txt, which fail.
func runWPT(t *testing.T, dir string, setUp func(t *testing.T, vm *VM, name string)) {
	files, err := filepath.Glob(dir + "/wpt/*.any.js")
	if err != nil || len(files) == 0 {
		t.Fatalf("no test files: %v", err)
	}
	known := knownList(t, dir+"/known-failures.txt")
	used := map[string]bool{}
	harness := readFile(t, "testdata/url/harness.js")
	total := 0
	for _, file := range files {
		name := filepath.Base(file)
		t.Run(name, func(t *testing.T) {
			vm := newURLVM(t)
			if _, err := vm.Eval(bg, harness); err != nil {
				t.Fatal(err)
			}
			setUp(t, vm, name)
			vm.setEvalTimeout(0)
			if _, err := vm.Eval(bg, readFile(t, file)); err != nil {
				t.Fatal(err)
			}
			if err := vm.RunUntilIdle(bg); err != nil {
				t.Fatal(err)
			}
			out, err := vm.Eval(bg, "JSON.stringify(__results)")
			if err != nil {
				t.Fatal(err)
			}
			var results []struct {
				Name    string
				Ok      bool
				Message string
			}
			if err := json.Unmarshal([]byte(out.(string)), &results); err != nil {
				t.Fatal(err)
			}
			if len(results) == 0 {
				t.Fatal("no test ran")
			}
			for _, r := range results {
				total++
				key := strconv.Quote(name + " " + r.Name)
				if known[key] {
					used[key] = true
					if r.Ok {
						t.Errorf("%s passes but is in known-failures.txt", key)
					}
					continue
				}
				if !r.Ok {
					t.Errorf("%s: %s", key, r.Message)
				}
			}
		})
	}
	for k := range known {
		if !used[k] && !t.Failed() {
			t.Errorf("%s is in known-failures.txt but did not run", k)
		}
	}
	t.Logf("%d tests", total)
}
