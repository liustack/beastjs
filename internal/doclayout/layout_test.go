// Copyright (c) 2026 The liustack/beastjs Authors.
// SPDX-License-Identifier: MIT
// Use of this source code is governed by the MIT license in LICENSE at the
// root of this repository.

package doclayout

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"
)

// Folders under docs/ that are not sections of the doc tree.
var notSections = []string{"archive", "research", "studies"}

// Length limits of a description, in characters.
const (
	englishMin, englishMax = 70, 160
	chineseMin, chineseMax = 25, 80
)

// meta reads the front matter of a doc: its key: value lines up to the closing
// ---, with the quotes of a value taken off. A list under a key (read_when) is
// skipped. It returns nil when the file has no front matter.
func meta(file string) map[string]string {
	data, err := os.ReadFile(file)
	if err != nil {
		return nil
	}
	rest, ok := strings.CutPrefix(string(data), "---\n")
	if !ok {
		return nil
	}
	head, _, ok := strings.Cut(rest, "\n---\n")
	if !ok {
		return nil
	}
	m := map[string]string{}
	for _, line := range strings.Split(head, "\n") {
		if line == "" || line[0] == ' ' || line[0] == '\t' || line[0] == '-' {
			continue
		}
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		value = strings.TrimSpace(value)
		if n := len(value); n >= 2 && (value[0] == '\'' && value[n-1] == '\'' || value[0] == '"' && value[n-1] == '"') {
			value = value[1 : n-1]
		}
		m[key] = value
	}
	return m
}

// problems checks the docs of the module in dir. Every doc is in a section
// folder. docs/internals holds the docs for developing the engine (audience
// dev), and the other sections the docs for people who use it (audience app).
// Every doc has an order of its own in its section, every section has an
// index.md with a title, an audience and an order of its own (an app section
// also an index.zh-CN.md), and every app doc has a description of the right
// length, a Chinese file with one too, and a {#english-id} at the end of each
// of its Chinese headings.
func problems(dir string) []string {
	var out []string
	add := func(format string, args ...any) { out = append(out, fmt.Sprintf(format, args...)) }
	docs := filepath.Join(dir, "docs")
	entries, err := os.ReadDir(docs)
	if err != nil {
		return []string{err.Error()}
	}
	sectionOrders := map[int]string{}
	for _, e := range entries {
		if !e.IsDir() {
			if strings.HasSuffix(e.Name(), ".md") {
				add("docs/%s is not in a section folder", e.Name())
			}
			continue
		}
		if slices.Contains(notSections, e.Name()) {
			continue
		}
		section := "docs/" + e.Name()
		want := "app"
		if e.Name() == "internals" {
			want = "dev"
		}
		index := meta(filepath.Join(docs, e.Name(), "index.md"))
		if index == nil {
			add("%s has no index.md with front matter", section)
		} else {
			if index["title"] == "" {
				add("%s/index.md has no title", section)
			}
			if n, err := strconv.Atoi(index["order"]); err != nil {
				add("%s/index.md has no order", section)
			} else if other, dup := sectionOrders[n]; dup {
				add("%s/index.md and %s/index.md have the same order %d", section, other, n)
			} else {
				sectionOrders[n] = section
			}
			if index["audience"] != want {
				add("%s/index.md has audience %q, want %s", section, index["audience"], want)
			}
		}
		orders := map[int]string{}
		walk := func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(p, ".md") || strings.HasSuffix(p, ".zh-CN.md") {
				return err
			}
			path := section + "/" + p
			m := meta(filepath.Join(docs, e.Name(), filepath.FromSlash(p)))
			if m == nil {
				add("%s has no front matter", path)
				return nil
			}
			if p == "index.md" {
				if want == "app" {
					checkChinese(add, filepath.Join(docs, e.Name(), "index.md"), path, false)
				}
				return nil
			}
			if m["audience"] != want {
				add("%s has audience %q but is in %s, where the docs are for audience %s", path, m["audience"], section, want)
			}
			if n, err := strconv.Atoi(m["order"]); err != nil {
				add("%s has no order", path)
			} else if other, dup := orders[n]; dup {
				add("%s and %s have the same order %d", path, other, n)
			} else {
				orders[n] = path
			}
			if m["audience"] == "app" {
				checkChinese(add, filepath.Join(docs, e.Name(), filepath.FromSlash(p)), path, true)
			}
			return nil
		}
		if err := fs.WalkDir(os.DirFS(filepath.Join(docs, e.Name())), ".", walk); err != nil {
			add("%s: %v", section, err)
		}
	}
	return out
}

var headingID = regexp.MustCompile(`\s\{#([^}\s]+)\}$`)

// checkChinese checks an app doc (or an index when described is false): its
// description, its Chinese file and the heading ids of it.
func checkChinese(add func(string, ...any), file, path string, described bool) {
	zhFile := strings.TrimSuffix(file, ".md") + ".zh-CN.md"
	zhPath := strings.TrimSuffix(path, ".md") + ".zh-CN.md"
	if described {
		checkDescription(add, path, meta(file)["description"], englishMin, englishMax)
	}
	zh := meta(zhFile)
	if zh == nil {
		add("%s has no Chinese file %s with front matter", path, zhPath)
		return
	}
	if described {
		checkDescription(add, zhPath, zh["description"], chineseMin, chineseMax)
	}
	en := headings(file)
	cn := headings(zhFile)
	if len(en) != len(cn) {
		add("%s has %d headings and %s has %d", path, len(en), zhPath, len(cn))
		return
	}
	for i, h := range en {
		m := headingID.FindStringSubmatch(cn[i])
		if m == nil {
			add("%s: the heading %q does not end with {#%s}", zhPath, cn[i], slug(h))
		} else if m[1] != slug(h) {
			add("%s: the heading %q has the id %s, and the English heading %q has %s", zhPath, cn[i], m[1], h, slug(h))
		}
	}
}

func checkDescription(add func(string, ...any), path, d string, lo, hi int) {
	n := utf8.RuneCountInString(d)
	switch {
	case d == "":
		add("%s has no description", path)
	case n < lo || n > hi:
		add("%s has a description of %d characters, want %d to %d", path, n, lo, hi)
	case strings.Contains(d, "`"):
		add("%s has backticks in its description: it is plain text", path)
	}
}

// headings returns the headings of a Markdown file outside code fences.
func headings(file string) []string {
	data, err := os.ReadFile(file)
	if err != nil {
		return nil
	}
	var out []string
	fence := false
	for _, line := range strings.Split(string(data), "\n") {
		if strings.HasPrefix(line, "```") {
			fence = !fence
		} else if !fence && strings.HasPrefix(line, "#") && strings.Contains(line, " ") {
			out = append(out, strings.TrimLeft(line, "# "))
		}
	}
	return out
}

// slug is the anchor GitHub gives a heading.
func slug(h string) string {
	h = headingID.ReplaceAllString(h, "")
	var b strings.Builder
	for _, r := range strings.ToLower(strings.ReplaceAll(h, "`", "")) {
		switch {
		case r == ' ':
			b.WriteByte('-')
		case r == '-' || r == '_' || r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r > 127:
			b.WriteRune(r)
		}
	}
	return b.String()
}

func TestDocLayoutOfTheRepository(t *testing.T) {
	for _, p := range problems(filepath.Join("..", "..")) {
		t.Error(p)
	}
}

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestProblemsAreFound(t *testing.T) {
	dir := t.TempDir()
	good := "A description that is long enough to be shown under the title of a page, in plain words."
	doc := func(rel, audience, order string) {
		text := "---\nsummary: S\ndescription: '" + good + "'\naudience: " + audience + "\n"
		if order != "" {
			text += "order: " + order + "\n"
		}
		write(t, filepath.Join(dir, "docs", rel), text+"---\n\n# Title\n")
	}
	index := func(section, order, audience string) {
		write(t, filepath.Join(dir, "docs", section, "index.md"), "---\ntitle: T\norder: "+order+"\naudience: "+audience+"\n---\n")
	}
	index("start", "1", "app")
	index("internals", "1", "dev") // the order of a section is its own
	index("deep", "2", "app")
	doc("start/a.md", "app", "1")
	doc("start/b.md", "app", "1")
	doc("start/c.md", "app", "")
	doc("internals/e.md", "app", "1")
	doc("deep/f.md", "dev", "1")
	doc("research/g.md", "dev", "")
	doc("stray.md", "app", "1")
	got := strings.Join(problems(dir), "\n")
	for _, want := range []string{
		"docs/start/b.md and docs/start/a.md have the same order 1",
		"docs/start/c.md has no order",
		"docs/internals/e.md has audience \"app\" but is in docs/internals, where the docs are for audience dev",
		"docs/deep/f.md has audience \"dev\" but is in docs/deep, where the docs are for audience app",
		"docs/stray.md is not in a section folder",
		"docs/start/index.md and docs/internals/index.md have the same order 1",
		"docs/start/a.md has no Chinese file",
		"docs/start/index.md has no Chinese file",
	} {
		other := strings.Replace(want, "docs/start/index.md and docs/internals/index.md", "docs/internals/index.md and docs/start/index.md", 1)
		if !strings.Contains(got, want) && !strings.Contains(got, other) {
			t.Errorf("no %q in:\n%s", want, got)
		}
	}
	if strings.Contains(got, "research") {
		t.Errorf("a folder that is no section is named:\n%s", got)
	}
}

func TestSectionNeedsAnIndex(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "docs", "start", "a.md"), "---\nsummary: S\naudience: app\norder: 1\n---\n")
	if got := strings.Join(problems(dir), "\n"); !strings.Contains(got, "docs/start has no index.md") {
		t.Errorf("problems:\n%s", got)
	}
}

func TestChineseFileIsChecked(t *testing.T) {
	dir := t.TempDir()
	long := "A description that is long enough to be shown under the title of a page, in plain words."
	write(t, filepath.Join(dir, "docs", "start", "index.md"), "---\ntitle: T\norder: 1\naudience: app\n---\n\n# Start\n")
	write(t, filepath.Join(dir, "docs", "start", "index.zh-CN.md"), "---\ntitle: T\norder: 1\naudience: app\n---\n\n# 开始 {#start}\n")
	write(t, filepath.Join(dir, "docs", "internals", "index.md"), "---\ntitle: T\norder: 2\naudience: dev\n---\n")
	write(t, filepath.Join(dir, "docs", "start", "a.md"),
		"---\nsummary: S\ndescription: '"+long+"'\naudience: app\norder: 1\n---\n\n# Go `versions`\n\n```sh\n# not a heading\n```\n\n## Second part\n")
	write(t, filepath.Join(dir, "docs", "start", "a.zh-CN.md"),
		"---\nsummary: S\ndescription: '太短'\naudience: app\norder: 1\n---\n\n# Go 版本\n\n## 第二部分 {#other}\n")
	got := strings.Join(problems(dir), "\n")
	for _, want := range []string{
		"docs/start/a.zh-CN.md has a description of 2 characters, want 25 to 80",
		"does not end with {#go-versions}",
		"has the id other, and the English heading \"Second part\" has second-part",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in:\n%s", want, got)
		}
	}
	if strings.Contains(got, "index") {
		t.Errorf("an index that is fine is named:\n%s", got)
	}
}
