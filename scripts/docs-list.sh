#!/usr/bin/env bash
# Copyright (c) 2026 The liustack/beastjs Authors.
# SPDX-License-Identifier: MIT
# Use of this source code is governed by the MIT license in LICENSE at the
# root of this repository.
#
# List docs/ with the summary and read_when from each file's front matter.
#
#   scripts/docs-list.sh           print the index
#   scripts/docs-list.sh --check   also fail when a doc has no summary, no
#                                  audience or no order, when a doc is in the
#                                  wrong folder, when a section has no index,
#                                  when README.md or README.zh-CN.md is
#                                  missing, or when an app doc and its Chinese
#                                  version do not match (below)
#
# Front matter format:
#
#   ---
#   summary: 'One line saying what the doc answers'
#   description: 'What the reader can do once they have read it' (app docs only)
#   audience: app
#   order: 2
#   read_when:
#     - Situation in which an agent should read it
#   ---
#
# read_when also accepts the inline form: read_when: [a, b]
#
# audience says who the doc is for: app (people who use the module or the
# beastjs command) or dev (people who change liustack/beastjs). order is a whole
# number that puts the doc in reading order within its folder.
#
# Layout: a doc lives in a section folder under docs/. The sections for apps
# (audience: app) are docs/start/ and docs/reference/, and docs/internals/ is
# for developing the engine (audience: dev). Each section folder has an
# index.md with a title, an audience and an order (an app section also an
# index.zh-CN.md). An index is not listed and holds no summary. --check fails
# when a doc is outside a section folder, when its audience is not that of its
# folder, or when an index is missing.
#
# An app doc docs/<section>/x.md has a Chinese version
# docs/<section>/x.zh-CN.md, changed in the same commit, whose front matter has
# the same keys in Chinese, the same audience and order, and
#
#   translatedFrom: <what scripts/doc-hash.sh docs/<section>/x.md prints>
#
# which is the first 12 hex digits of the SHA-256 of the English file. --check
# fails when an app doc has no Chinese version, when translatedFrom is not the
# hash of the English file as it is now (the warning gives the hash), when
# audience or order differ from the English, when a *.zh-CN.md has no summary,
# and when a *.zh-CN.md is not next to an app doc (a dev doc is English only).
# The index lists the English docs only. README.md and README.zh-CN.md have
# their own rule (AGENTS.md).
#
# The description of an app doc, the order of each doc in its section and the
# {#english-id} at the end of each Chinese heading are checked by the Go test in
# internal/doclayout.
set -euo pipefail

root="$(cd "$(dirname "$0")/.." && pwd)"
docs="$root/docs"
check=false
case "${1:-}" in
  "") ;;
  --check) check=true ;;
  *) echo "usage: $0 [--check]" >&2; exit 2 ;;
esac

if [ ! -d "$docs" ]; then
  echo "no docs/ directory at $root" >&2
  exit 1
fi

# Drafts and history are not part of the index. A *.zh-CN.md file is the
# Chinese version of the English doc next to it, so it is not listed again, and
# an index.md holds no summary, so it is not listed either. allfiles has the
# indexes too, for the checks of audience, order and folder.
allfiles="$(cd "$root" && find docs -type f -name '*.md' -not -name '*.zh-CN.md' \
  -not -path 'docs/archive/*' -not -path 'docs/research/*' | LC_ALL=C sort)"
files="$(printf '%s\n' "$allfiles" | grep -v '/index\.md$' || true)"

# entry FILE: the lines of FILE in the index, or status 1 when its front matter
# has no summary.
entry() {
  awk -v path="$1" '
    function unquote(s) {
      sub(/^[ \t]+/, "", s); sub(/[ \t]+$/, "", s)
      if (s ~ /^'\''.*'\''$/ || s ~ /^".*"$/) s = substr(s, 2, length(s) - 2)
      return s
    }
    NR == 1 { if ($0 != "---") exit; inside = 1; next }
    inside && $0 == "---" { closed = 1; exit }
    inside && /^summary:/ { sub(/^summary:/, ""); summary = unquote($0); list = 0; next }
    inside && /^read_when:/ {
      rest = $0; sub(/^read_when:/, "", rest); rest = unquote(rest)
      if (rest ~ /^\[.*\]$/) {
        rest = substr(rest, 2, length(rest) - 2)
        n = split(rest, items, ",")
        for (i = 1; i <= n; i++) { item = unquote(items[i]); if (item != "") when = when (when == "" ? "" : " | ") item }
        list = 0
      } else list = 1
      next
    }
    inside && list && /^[ \t]+-[ \t]+/ {
      item = $0; sub(/^[ \t]+-[ \t]+/, "", item); item = unquote(item)
      when = when (when == "" ? "" : " | ") item
      next
    }
    inside && /^[^ \t]/ { list = 0 }
    END {
      if (!closed || summary == "") exit 1
      print path " - " summary
      if (when != "") print "  Read when: " when
    }
  ' "$root/$1"
}

# field FILE KEY: the value of the key KEY in the front matter of FILE, or
# nothing.
field() {
  awk -v key="$2" '
    NR == 1 { if ($0 != "---") exit; next }
    $0 == "---" { exit }
    index($0, key ":") == 1 {
      v = substr($0, length(key) + 2); sub(/^[ \t]+/, "", v); sub(/[ \t]+$/, "", v)
      if (v ~ /^'\''.*'\''$/ || v ~ /^".*"$/) v = substr(v, 2, length(v) - 2)
      print v; exit
    }
  ' "$root/$1"
}

missing=0
listed=0
while IFS= read -r file; do
  [ -n "$file" ] || continue
  out="$(entry "$file")" || {
    missing=$((missing + 1))
    echo "warning: $file has no front matter summary" >&2
    continue
  }
  echo "$out"
  listed=$((listed + 1))
done <<EOF
$files
EOF

if [ "$listed" -eq 0 ]; then
  echo "No docs with front matter found in docs/"
fi
echo
echo 'Reminder: before coding, check the "Read when" hints above and read the docs that apply.'

$check || exit 0

unpaired=0
for file in README.md README.zh-CN.md; do
  if [ ! -f "$root/$file" ]; then
    echo "warning: $file is missing" >&2
    unpaired=$((unpaired + 1))
  fi
done

# sha FILE: the first 12 hex digits of the SHA-256 of FILE, as
# scripts/doc-hash.sh prints it.
sha() { "$BASH" "$root/scripts/doc-hash.sh" "$root/$1"; }
if ! command -v sha256sum > /dev/null 2>&1 && ! command -v shasum > /dev/null 2>&1; then
  echo "docs-list.sh: --check needs sha256sum or shasum" >&2
  exit 1
fi

# Every doc has an audience (app or dev) and an order (a whole number), and it
# is in a section folder: docs/internals/ for dev, another folder for app.
while IFS= read -r file; do
  [ -n "$file" ] || continue
  audience="$(field "$file" audience)"
  order="$(field "$file" order)"
  case "$audience" in
    app|dev) ;;
    "")
      echo "warning: $file has no audience: it must be app or dev" >&2
      unpaired=$((unpaired + 1)) ;;
    *)
      echo "warning: $file has audience: $audience, and the audiences are app and dev" >&2
      unpaired=$((unpaired + 1)) ;;
  esac
  case "$order" in
    "")
      echo "warning: $file has no order: it must be a whole number" >&2
      unpaired=$((unpaired + 1)) ;;
    *[!0-9]*)
      echo "warning: $file has order: $order, and an order is a whole number" >&2
      unpaired=$((unpaired + 1)) ;;
  esac
  case "$file" in
    docs/*/*) ;;
    *)
      echo "warning: $file is not in a section folder (docs/start/, docs/reference/ or docs/internals/)" >&2
      unpaired=$((unpaired + 1))
      continue ;;
  esac
  case "$file" in
    docs/internals/*) in_internals=true ;;
    *) in_internals=false ;;
  esac
  if [ "$audience" = app ] && $in_internals; then
    echo "warning: $file is an app doc and is in docs/internals/: app docs are in the other sections" >&2
    unpaired=$((unpaired + 1))
  fi
  if [ "$audience" = dev ] && ! $in_internals; then
    echo "warning: $file is a dev doc and is not in docs/internals/" >&2
    unpaired=$((unpaired + 1))
  fi
  case "$file" in
    */index.md)
      if [ -z "$(field "$file" title)" ]; then
        echo "warning: $file has no title" >&2
        unpaired=$((unpaired + 1))
      fi ;;
  esac
done <<EOF2
$allfiles
EOF2

# Every section folder has an index.md, and an app section an index.zh-CN.md.
sections="$(cd "$root" && find docs -mindepth 1 -maxdepth 1 -type d -not -name archive -not -name research -not -name studies | LC_ALL=C sort)"
while IFS= read -r section; do
  [ -n "$section" ] || continue
  if [ ! -f "$root/$section/index.md" ]; then
    echo "warning: $section/index.md is missing" >&2
    unpaired=$((unpaired + 1))
  fi
  if [ "$section" != docs/internals ] && [ ! -f "$root/$section/index.zh-CN.md" ]; then
    echo "warning: $section/index.zh-CN.md is missing" >&2
    unpaired=$((unpaired + 1))
  fi
done <<EOF2
$sections
EOF2

# Each app doc has a Chinese version translated from it as it is now, with the
# same audience and order.
while IFS= read -r file; do
  [ -n "$file" ] || continue
  [ "$(field "$file" audience)" = app ] || continue
  zh="${file%.md}.zh-CN.md"
  if [ ! -f "$root/$zh" ]; then
    echo "warning: $file is an app doc and has no Chinese version $zh" >&2
    unpaired=$((unpaired + 1))
    continue
  fi
  want="$(sha "$file")"
  from="$(field "$zh" translatedFrom)"
  if [ -z "$from" ]; then
    echo "warning: $zh has no translatedFrom: $want (the hash of $file)" >&2
    unpaired=$((unpaired + 1))
  elif [ "$from" != "$want" ]; then
    echo "warning: $zh is translated from another version of $file (translatedFrom: $from, now $want): change the Chinese to match and set translatedFrom: $want" >&2
    unpaired=$((unpaired + 1))
  fi
  for key in audience order; do
    if [ "$(field "$zh" "$key")" != "$(field "$file" "$key")" ]; then
      echo "warning: $zh has $key: $(field "$zh" "$key"), and $file has $key: $(field "$file" "$key"): the two must be the same" >&2
      unpaired=$((unpaired + 1))
    fi
  done
done <<EOF2
$allfiles
EOF2

# A Chinese version is only next to an app doc, and has a summary of its own
# (an index holds none).
zhs="$(cd "$root" && find docs -type f -name '*.zh-CN.md' | LC_ALL=C sort)"
while IFS= read -r zh; do
  [ -n "$zh" ] || continue
  en="${zh%.zh-CN.md}.md"
  if [ ! -f "$root/$en" ] || [ "$(field "$en" audience)" != app ]; then
    echo "warning: $zh is next to no app doc: only a doc with audience: app in its front matter has a Chinese version ($en)" >&2
    unpaired=$((unpaired + 1))
  fi
  case "$zh" in
    */index.zh-CN.md) continue ;;
  esac
  if ! entry "$zh" > /dev/null; then
    echo "warning: $zh has no front matter summary" >&2
    unpaired=$((unpaired + 1))
  fi
done <<EOF2
$zhs
EOF2

if [ $((missing + unpaired)) -gt 0 ]; then
  exit 1
fi
