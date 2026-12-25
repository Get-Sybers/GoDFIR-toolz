#!/usr/bin/env bash
# godaemonhunter contract smoke: the default (bare) run over generated
# fixtures asserts the layered pipeline — Layer 1 into knowledge/, enriched
# daemon output, exactly one aggregate JSON line — plus idempotency, the
# config-error exit, the argv pass-through and a stream-scoped run.
#
# Default: builds and runs the hardened image (docker, repo root).
# CONTRACT_LOCAL=1 installs the godaemonhunter and the gomount the Dockerfile
# pins with the host Go toolchain instead (the collection in the fixtures is
# hunted through gomount, in either mode).
set -euo pipefail

here="$(cd "$(dirname "$0")" && pwd)"
tool_dir="$(dirname "$here")"
repo="$(dirname "$tool_dir")"
work="$(mktemp -d)"
# the image writes its output as uid 2000: what the host user cannot remove
# is left for the OS's tmp reaper rather than failing a passed test
trap 'rm -rf "$work" 2>/dev/null || true' EXIT

in="$work/in" out="$work/out" scratch="$work/scratch"
mkdir -p "$in" "$out" "$scratch"
(cd "$tool_dir" && go run test/fixtures/gen.go "$in")

run() {
  local code=0
  if [[ "${CONTRACT_LOCAL:-0}" == "1" ]]; then
    env GODAEMONHUNTER_INPUT_DIR="$in" GODAEMONHUNTER_OUT_DIR="$out" \
      GODAEMONHUNTER_WORK_DIR="$scratch" GOMOUNT_BIN="$work/gomount" \
      "$work/godaemonhunter" >"$work/stdout" 2>"$work/stderr" || code=$?
  else
    docker run --rm --network none --read-only --cap-drop ALL \
      --security-opt no-new-privileges \
      --tmpfs /work:rw,nosuid,nodev,uid=2000,gid=2000 \
      -v "$in:/input:ro" -v "$out:/output" \
      get-sybers/godaemonhunter:latest >"$work/stdout" 2>"$work/stderr" || code=$?
  fi
  return "$code"
}

if [[ "${CONTRACT_LOCAL:-0}" == "1" ]]; then
  tool_version="$(sed -nE 's/^ARG TOOL_VERSION=//p' "$tool_dir/Dockerfile" | head -n 1)"
  [[ -n "$tool_version" ]] || {
    echo "TOOL_VERSION not found in $tool_dir/Dockerfile" >&2; exit 1
  }
  GOWORK=off GOBIN="$work" CGO_ENABLED=0 go install "github.com/Get-Sybers/godaemonhunter@v${tool_version}"
  # the gomount the image bakes (GOMOUNT_VERSION), so the local run hunts
  # the fixture collection exactly as the container does
  gomount_version="$(sed -nE 's/^ARG GOMOUNT_VERSION=//p' "$tool_dir/Dockerfile" | head -n 1)"
  [[ -n "$gomount_version" ]] || {
    echo "GOMOUNT_VERSION not found in $tool_dir/Dockerfile" >&2; exit 1
  }
  GOWORK=off GOBIN="$work" CGO_ENABLED=0 go install "github.com/Get-Sybers/gomount@v${gomount_version}"
else
  (cd "$repo" && docker build -q -t get-sybers/godaemonhunter:latest -f godaemonhunter/Dockerfile .)
  chmod 777 "$out"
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
assert len(s['streams']) == 7, s['streams']" || fail "default run is not all streams"
ls "$out"/knowledge/*/gousers.jsonl >/dev/null 2>&1 || fail "knowledge store missing"
# Layer 2 is flat: one <subtool>/<asset-id>.jsonl per parser and evidence asset
grep -q '"UIDName":"alice"' "$out"/goauditd/*.jsonl || fail "enrichment missing"
grep -q '"Hostname":"web01"' "$out"/goauditd/*.jsonl || fail "Host block missing"
# the Mac surface in the same run: Layer 1 from the property lists, launchd in the service stream
ls "$out"/knowledge/*/gomacusers.jsonl >/dev/null 2>&1 || fail "gomacusers knowledge missing"
grep -q '"PrettyName":"macOS 12.7.3 (21H1015)"' "$out"/knowledge/*/gomachost.jsonl || fail "gomachost os_release missing"
grep -q '"Label":"org.keepassxc.KeePassXC"' "$out"/golaunchd/*.jsonl || fail "golaunchd job missing"
grep -q '"Ident":"opendirectoryd"' "$out"/gosyslog/*.jsonl || fail "install.log not parsed"
# the UAC collection beside the loose tree is hunted ON as its own host:
# gomount reads the archive's [root]/ tree, the knowledge store lands under
# the archive's name, the records in a file of their own that is named by the
# archive's hash, the summary lists it
coll="uac-web02-linux-20260101000000.tar.gz"
python3 -c "
import json; s=json.load(open('$work/stdout'))
assert '$coll' in s.get('collections', []), s.get('collections')
assert '$coll' in s.get('images', []), s.get('images')" || fail "the UAC collection is not among the hunted hosts"
grep -q '"Hostname":"web02"' "$out/knowledge/$coll/"*/gohost.jsonl || fail "collection knowledge store missing (gohost web02)"
records="$(grep -l '"Image":"'"$coll"'"' "$out"/gosyslog/*.jsonl)" || fail "collection records lack the archive origin"
[[ "$(wc -l <<<"$records")" == "1" ]] || fail "the collection's records are spread over several files: $records"
grep -q '"Timezone":"Europe/Tallinn"' "$records" || fail "collection records not enriched by its own knowledge store (Host.Timezone)"

# A rerun rebuilds the flat files from the start (the engine truncates each at its
# first record), so the same files with the same content have to come out.
tree() { (cd "$out" && find . -type f -exec sha256sum {} + | sort -k 2); }
before="$(tree)"
code=0
run || code=$?
[[ $code -eq 0 ]] || fail "rerun exit $code"
[[ "$(field status)" == "ok" && "$(field failed)" == "0" ]] || fail "rerun: $(cat "$work/stdout")"
[[ "$(tree)" == "$before" ]] || fail "the rerun changed the output tree: $(diff <(echo "$before") <(tree))"

code=0
if [[ "${CONTRACT_LOCAL:-0}" == "1" ]]; then
  env GODAEMONHUNTER_INPUT_DIR="$in/missing" GODAEMONHUNTER_OUT_DIR="$out" \
    GODAEMONHUNTER_WORK_DIR="$scratch" GOMOUNT_BIN="$work/gomount" \
    "$work/godaemonhunter" hunt >"$work/stdout" 2>"$work/stderr" || code=$?
  [[ $code -eq 2 ]] || fail "config-error exit $code, want 2"

  # argv debug pass-through (decision 16: the modes ride the dispatcher):
  # gosyslog -f on the fixture streams records to stdout.
  "$work/godaemonhunter" gosyslog -f "$in/var/log/syslog" -q \
    >"$work/argv-out" 2>"$work/stderr" || fail "argv pass-through exit $?"
  grep -q '"Tool":"gosyslog"' "$work/argv-out" || fail "argv pass-through emitted no gosyslog record"

  # stream-scoped run (decision 17: the parameter is a byakugan model
  # word): `process` runs Layer 1 + that stream's parsers, nothing else.
  out2="$work/out2"
  mkdir -p "$out2"
  env GODAEMONHUNTER_INPUT_DIR="$in" GODAEMONHUNTER_OUT_DIR="$out2" \
    GODAEMONHUNTER_WORK_DIR="$scratch" GOMOUNT_BIN="$work/gomount" \
    "$work/godaemonhunter" process >"$work/stdout" 2>"$work/stderr" || fail "stream run exit $?"
  [[ "$(field status)" == "ok" ]] || fail "stream run status $(field status)"
  [[ -d "$out2/goauditd" ]] || fail "process stream did not run goauditd"
  [[ ! -d "$out2/gotrash" ]] || fail "gotrash ran outside its stream"
  [[ -d "$out2/knowledge" ]] || fail "stream run skipped Layer 1"
  "$work/godaemonhunter" registry >/dev/null 2>&1 && fail "unfed model word accepted"
fi

echo "godaemonhunter contract smoke: PASS"
