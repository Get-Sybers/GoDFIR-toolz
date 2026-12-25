#!/usr/bin/env bash
# ==============================================================================
# go-conform.sh — the Go conformance gate (go-standards.md §12).
#
# Runs, across every module in the workspace: a module-path check, gofmt -l,
# go vet, go build, go test, a go:generate drift check, and a structural lint
# (no exported Get* accessors). Exits non-zero on any failure.
#
# Usage: scripts/go-conform.sh [module-dir ...]   (default: all workspace modules)
# ==============================================================================
set -uo pipefail
cd "$(dirname "$(readlink -f "$0")")/.." || exit 2
ROOT="$PWD"

if [[ -t 1 && -z "${NO_COLOR:-}" ]]; then
  OK=$'\033[38;5;172m'
  ERR=$'\033[38;5;167m'
  RST=$'\033[0m'
else OK='' ERR='' RST=''; fi
pass=0
fail=0
ok() {
  printf '%s[ ok ]%s %s\n' "$OK" "$RST" "$*"
  pass=$((pass + 1))
}
bad() {
  printf '%s[fail]%s %s\n' "$ERR" "$RST" "$*" >&2
  fail=$((fail + 1))
}

WANT_PREFIX="github.com/Get-Sybers/GoDFIR-toolz"

# workspace modules (from go.work), or the args given
modules() {
  if [[ $# -gt 0 ]]; then
    printf '%s\n' "$@"; return
  fi
  go work edit -json | sed -n 's/.*"DiskPath": "\(.*\)".*/\1/p'
}

mapfile -t MODS < <(modules "$@") # array preserves paths with spaces; no word-split/glob
for m in "${MODS[@]}"; do
  d="$ROOT/${m#./}"
  name="${m#./}"
  [[ -f "$d/go.mod" ]] || {
    bad "$name: no go.mod"; continue
  }

  # module path convention (go-standards.md §1)
  mp=$(sed -n 's/^module //p' "$d/go.mod")
  case "$mp" in
    "$WANT_PREFIX"/*) : ;;
    *) bad "$name: module path $mp is not under $WANT_PREFIX" ;;
  esac

  # gofmt — a gofmt error (e.g. a parse error) fails the check, never passes silently
  if ! unformatted=$(gofmt -l "$d" 2>/tmp/gc.fmt.err); then
    bad "$name: gofmt errored:"
    head -6 /tmp/gc.fmt.err >&2
  elif [[ -n "$unformatted" ]]; then
    bad "$name: gofmt needed: $unformatted"
  fi

  # no exported Get* accessors (go-standards.md §6)
  getters=$(grep -rnE 'func (\([^)]*\) )?Get[A-Z]' "$d" --include=*.go 2>/dev/null | grep -v '_test.go' || true)
  [[ -z "$getters" ]] || bad "$name: exported Get* accessor(s):"$'\n'"$getters"

  if (cd "$d" && go vet ./...) 2>/tmp/gc.err; then
    ok "$name: vet"
  else
    bad "$name: vet"
    head -6 /tmp/gc.err >&2
  fi
  if (cd "$d" && go build ./...) 2>/tmp/gc.err; then
    ok "$name: build"
  else
    bad "$name: build"
    head -6 /tmp/gc.err >&2
  fi
  if (cd "$d" && go test ./... >/tmp/gc.out 2>&1); then
    ok "$name: test"
  else
    bad "$name: test"
    grep -E '^(FAIL|---|panic)' /tmp/gc.out | head -8 >&2
  fi

  # go:generate drift: only if the module declares any directive
  if grep -rql '//go:generate' "$d" --include=*.go 2>/dev/null; then
    (cd "$d" && go generate ./...) >/dev/null 2>&1
    if ! drift=$(cd "$ROOT" && git status --porcelain -- "${m#./}" 2>/tmp/gc.git.err); then
      bad "$name: generate drift check — git status failed:"
      head -3 /tmp/gc.git.err >&2
    elif [[ -z "$drift" ]]; then
      ok "$name: generate (no drift)"
    else
      bad "$name: go:generate drift"
      echo "$drift" >&2
    fi
  fi
done

echo
if [[ $fail -eq 0 ]]; then
  printf '%sconform: %d checks passed%s\n' "$OK" "$pass" "$RST"; exit 0
else
  printf '%sconform: %d passed, %d FAILED%s\n' "$ERR" "$pass" "$fail" "$RST"; exit 1
fi
