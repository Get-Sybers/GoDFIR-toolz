#!/usr/bin/env bash
# gowindowlicker contract smoke: the default (bare) run over the packages'
# testdata asserts the sweep — every parser over one evidence tree, each into
# its own <OUT_DIR>/<subtool>/ tree, exactly one aggregate JSON line — plus
# idempotency, the config-error exit, the argv pass-through and a
# single-subtool run. The testdata comes from the published module, at the
# version the Dockerfile pins, so the test needs a Go toolchain.
#
# Default: builds and runs the hardened image (docker, the REPO ROOT as
# context). IMAGE=<ref> reuses a built image instead of building;
# CONTRACT_LOCAL=1 installs the binary with the host Go toolchain instead.
set -euo pipefail

here="$(cd "$(dirname "$0")" && pwd)"
tool_dir="$(dirname "$here")"
work="$(mktemp -d)"
# the image writes its output as uid 2000: what the host user cannot remove
# is left for the OS's tmp reaper rather than failing a passed test
trap 'rm -rf "$work" 2>/dev/null || true' EXIT

tool_version="$(sed -nE 's/^ARG TOOL_VERSION=//p' "$tool_dir/Dockerfile" | head -n 1)"
[[ -n "$tool_version" ]] || {
  echo "TOOL_VERSION not found in $tool_dir/Dockerfile" >&2; exit 1
}
export GOWORK=off
# from an empty directory: no go.mod or go.work of this repository has a say
module="$(cd "$work" && go mod download -json "github.com/Get-Sybers/gowindowlicker@v${tool_version}" \
  | python3 -c 'import json, sys; print(json.load(sys.stdin)["Dir"])')"

# One evidence tree from the parser packages' own testdata; goese and
# gojle have none (their formats are exercised in-package), so the sweep also
# proves that an absent artefact class reports "nothing" without failing.
in="$work/in" out="$work/out" scratch="$work/scratch"
mkdir -p "$in/Windows/Prefetch" "$in/Windows/System32/config" \
  "$in/Windows/System32/winevt/Logs" "$in/Windows/appcompat/Programs" \
  "$in/\$Recycle.Bin/S-1-5-21-1" "$in/Users/analyst/Desktop" \
  "$in/Users/analyst/AppData/Local/ConnectedDevicesPlatform/L.analyst" \
  "$out" "$scratch"
cp "$module/prefetch/testdata/NOTEPAD.EXE-5C7A6B9D.pf" "$in/Windows/Prefetch/"
cp "$module/rb/testdata/_IQ3K5N7.docx" "$in/\$Recycle.Bin/S-1-5-21-1/"
cp "$module/mft/testdata/_MFT" "$in/"
cp "$module/amcache/testdata/Amcache.hve" "$in/Windows/appcompat/Programs/"
cp "$module/appcompat/testdata/SYSTEM" "$in/Windows/System32/config/"
cp "$module/re/testdata/SOFTWARE" "$in/Windows/System32/config/"
cp "$module/evtx/testdata/Empty.evtx" "$in/Windows/System32/winevt/Logs/"
cp "$module/sbe/testdata/NTUSER.DAT" "$in/Users/analyst/"
cp "$module/le/testdata/sample.lnk" "$in/Users/analyst/Desktop/"
cp "$module/wxt/testdata/ActivitiesCache.db" "$in/Users/analyst/AppData/Local/ConnectedDevicesPlatform/L.analyst/"
chmod -R a+rX "$in"
chmod 777 "$out" "$scratch"

run() {
  local code=0
  if [[ "${CONTRACT_LOCAL:-0}" == "1" ]]; then
    env GOWINDOWLICKER_INPUT_DIR="$in" GOWINDOWLICKER_OUT_DIR="$out" \
      GOWINDOWLICKER_WORK_DIR="$scratch" GORE_BATCH="$module/re/batch/default.reb" \
      "$work/gowindowlicker" >"$work/stdout" 2>"$work/stderr" || code=$?
  else
    docker run --rm --network none --read-only --cap-drop ALL \
      --security-opt no-new-privileges \
      --tmpfs /work:rw,nosuid,nodev,uid=2000,gid=2000 --tmpfs /tmp:rw,uid=2000,gid=2000 \
      -v "$in:/input:ro" -v "$out:/output" \
      "$IMAGE" >"$work/stdout" 2>"$work/stderr" || code=$?
  fi
  return "$code"
}

if [[ "${CONTRACT_LOCAL:-0}" == "1" ]]; then
  GOBIN="$work" CGO_ENABLED=0 go install "github.com/Get-Sybers/gowindowlicker@v${tool_version}"
elif [[ -z "${IMAGE:-}" ]]; then
  IMAGE=get-sybers/gowindowlicker:latest
  (cd "$(dirname "$tool_dir")" && docker build -q -t "$IMAGE" -f gowindowlicker/Dockerfile .)
fi

fail() {
  echo "FAIL: $*" >&2
  cat "$work/stderr" >&2 || true; exit 1
}
field() { python3 -c "import json;print(json.load(open('$work/stdout'))['$1'])"; }

code=0
run || code=$?
[[ $code -eq 0 ]] || fail "default run exit $code, want 0"
[[ "$(wc -l <"$work/stdout")" == "1" ]] || fail "stdout is not one line"
[[ "$(field status)" == "ok" ]] || fail "status $(field status)"
python3 -c "
import json; s=json.load(open('$work/stdout'))
assert len(s['subtools']) == 12, [t['tool'] for t in s['subtools']]
assert s['failed'] == 0, s" || fail "sweep did not run all 12 parsers cleanly"
# the records are flat: one <subtool>/<asset-id>.jsonl per parser and evidence asset
for parser in goprefetch gorb gosbe; do
  compgen -G "$out/$parser/*.jsonl" >/dev/null || fail "$parser output missing"
done
grep -q '"FileName":' "$out"/gorb/*.jsonl || fail "gorb record shape missing"

# A rerun rebuilds the flat files from the start (the engine truncates each at its
# first record), so the same files with the same content have to come out. One
# field moves by itself: gole records when its source was last read.
tree() {
  (cd "$out" && find . -type f | sort | while IFS= read -r file; do
    printf '%s %s\n' "$file" "$(sed -E 's/"SourceAccessed":"[^"]*"//g' "$file" | sha256sum)"
  done)
}
before="$(tree)"
code=0
run || code=$?
[[ $code -eq 0 ]] || fail "rerun exit $code"
[[ "$(field status)" == "ok" && "$(field failed)" == "0" ]] || fail "rerun: $(cat "$work/stdout")"
[[ "$(tree)" == "$before" ]] || fail "the rerun changed the output tree: $(diff <(echo "$before") <(tree))"

if [[ "${CONTRACT_LOCAL:-0}" == "1" ]]; then
  code=0
  env GOWINDOWLICKER_INPUT_DIR="$in/missing" GOWINDOWLICKER_OUT_DIR="$out" \
    GOWINDOWLICKER_WORK_DIR="$scratch" \
    "$work/gowindowlicker" lick >"$work/stdout" 2>"$work/stderr" || code=$?
  [[ $code -eq 2 ]] || fail "config-error exit $code, want 2"

  # argv debug pass-through (the modes ride the dispatcher): gorb -f on the
  # fixture streams the record to stdout.
  "$work/gowindowlicker" gorb -f "$in/\$Recycle.Bin/S-1-5-21-1/_IQ3K5N7.docx" -q \
    >"$work/argv-out" 2>"$work/stderr" || fail "argv pass-through exit $?"
  grep -q '"FileType":"[$]I"' "$work/argv-out" || fail "argv pass-through emitted no gorb record"

  # single-subtool run: its canonical env block, its ordinary summary line.
  out2="$work/out2"
  mkdir -p "$out2"
  env GOSBE_INPUT_DIR="$in" GOSBE_OUT_DIR="$out2" GOSBE_WORK_DIR="$scratch" \
    "$work/gowindowlicker" gosbe >"$work/stdout" 2>"$work/stderr" || fail "subtool run exit $?"
  [[ "$(field tool)" == "gosbe" ]] || fail "subtool summary names $(field tool)"
  compgen -G "$out2/*.jsonl" >/dev/null || fail "subtool run wrote nothing"
fi

echo "gowindowlicker contract smoke: PASS"
