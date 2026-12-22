// Copyright (c) 2026 The liustack/beastjs Authors.
// SPDX-License-Identifier: MIT
// Use of this source code is governed by the MIT license in LICENSE at the
// root of this repository.

package beastjs

import (
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/liustack/beastjs/internal/goversion"
)

// TestLinkedData builds programs and looks at which of go-intl's packs they
// link: a program that uses Intl and Temporal reads the dates and zone names
// it needs, and leaves the host-zone guessing tables out, and one built with
// the tag beastjs_nointl links only the normalization data of URL.
func TestLinkedData(t *testing.T) {
	if testing.Short() {
		t.Skip("builds programs")
	}
	for _, probe := range []struct {
		dir, tags    string
		links, skips []string
	}{
		{"testdata/intl/linkprobe", "", []string{"qjsCore", "qjsNames", "qjsCJDict", "qjsTZ", "qjsDates", "qjsZoneNames", "qjsNorm"}, []string{"qjsHostZones"}},
		{"testdata/intl/linkprobedtf", "", []string{"qjsCore", "qjsDates", "qjsZoneNames"}, []string{"qjsHostZones"}},
		{"testdata/url/linkprobe", "beastjs_nointl", []string{"qjsNorm"}, []string{"qjsCore", "qjsNames", "qjsCJDict", "qjsTZ", "qjsDates", "qjsZoneNames", "qjsHostZones"}},
	} {
		linked := linkedSymbols(t, probe.dir, probe.tags)
		const pkg = "github.com/liustack/beastjs/internal/gointl."
		for _, name := range probe.links {
			if !linked[pkg+name] {
				t.Errorf("%s does not link %s", probe.dir, name)
			}
		}
		for _, name := range probe.skips {
			if linked[pkg+name] {
				t.Errorf("%s links %s", probe.dir, name)
			}
		}
	}
}

// linkedSymbols builds the program in dir with tags, runs it and returns the
// symbols it links.
func linkedSymbols(t *testing.T, dir, tags string) map[string]bool {
	bin := filepath.Join(t.TempDir(), filepath.Base(dir))
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}
	if out, err := exec.Command("go", "build", "-tags", goversion.WithTags(tags), "-o", bin, "./"+dir).CombinedOutput(); err != nil {
		t.Fatalf("go build %s: %v\n%s", dir, err, out)
	}
	if out, err := exec.Command(bin).CombinedOutput(); err != nil {
		t.Fatalf("%s: %v\n%s", dir, err, out)
	}
	out, err := exec.Command("go", "tool", "nm", bin).Output()
	if err != nil {
		t.Fatal(err)
	}
	linked := map[string]bool{}
	for _, line := range strings.Split(string(out), "\n") {
		if f := strings.Fields(line); len(f) > 0 {
			linked[f[len(f)-1]] = true
		}
	}
	return linked
}
