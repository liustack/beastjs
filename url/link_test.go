// Copyright (c) 2026 The liustack/beastjs Authors.
// SPDX-License-Identifier: MIT
// Use of this source code is governed by the MIT license in LICENSE at the
// root of this repository.

package url

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// A program that uses URL links the normalization tables IDNA reads, and
// none of the data of Intl and Temporal.
func TestLinksOnlyNormalization(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a program")
	}
	bin := filepath.Join(t.TempDir(), "linkprobe")
	if out, err := exec.Command("go", "build", "-o", bin, "./testdata/linkprobe").CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	if out, err := exec.Command(bin).CombinedOutput(); err != nil {
		t.Fatalf("linkprobe: %v\n%s", err, out)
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
	const pkg = "github.com/liustack/beastjs/internal/gointl."
	if !linked[pkg+"qjsNorm"] {
		t.Errorf("the program does not link qjsNorm")
	}
	for _, name := range []string{"qjsCore", "qjsNames", "qjsCJDict", "qjsTZ", "qjsDates", "qjsZoneNames", "qjsHostZones"} {
		if linked[pkg+name] {
			t.Errorf("the program links %s", name)
		}
	}
}
