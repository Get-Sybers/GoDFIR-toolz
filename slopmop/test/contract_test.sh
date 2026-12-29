#!/usr/bin/env bash
# The framework conformance smoke test (docs/framework 06.5 / 09.5), as every
# self-orchestrating tool has it, plus what slopmop read of the two fixtures
# (4) — the tool and its env prefix derive from the directory. IMAGE=<ref>
# reuses a built image; GODFIR_BIN=<path> runs a host binary instead.
set -euo pipefail

here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
tool_dir="$(dirname "$here")"
tool="$(basename "$tool_dir")"
prefix="$(printf '%s' "$tool" | tr '[:lower:]-' '[:upper:]_')"
contract="$tool_dir/contract.yml"
have_python() { command -v python3 >/dev/null 2>&1; }
have_python || {
  echo "contract_test: python3 is required" >&2; exit 2
}

scratch="$(mktemp -d)"
trap 'rm -rf "$scratch" 2>/dev/null || true' EXIT
# The fixtures are copied so the container's uid 2000 can read them whatever
# the checkout's permissions are; the output root is world-writable for the
# same reason.
input="$scratch/input"
output="$scratch/output"
work="$scratch/work"
mkdir -p "$input" "$output" "$work"
if [[ -d "$here/fixtures" ]]; then cp -R "$here/fixtures/." "$input/"; fi
rm -f "$input/.keep"
chmod -R a+rX "$input"
chmod 777 "$output" "$work"
items="$(find "$input" -type f | wc -l)"
expect=0
[[ "$items" -gt 0 ]] || expect=1
[[ -n "${EXPECT_EXIT:-}" ]] && expect="$EXPECT_EXIT"

# run <envfile> <stdout> <stderr>: one batch invocation; returns its exit code.
run() {
  local envfile="$1" out="$2" err="$3" rc=0
  if [[ -n "${GODFIR_BIN:-}" ]]; then
    (
      while IFS='=' read -r name value; do export "$name=$value"; done <"$envfile"
      "$GODFIR_BIN"
    ) >"$out" 2>"$err" || rc=$?
  else
    docker run --rm --network none --read-only \
      --tmpfs /work:rw,nosuid,nodev,uid=2000,gid=2000 --tmpfs /tmp:rw,uid=2000,gid=2000 \
      --cap-drop ALL --security-opt no-new-privileges \
      -v "$input:/input:ro" -v "$output:/output" \
      --env-file "$envfile" "$IMAGE" >"$out" 2>"$err" || rc=$?
  fi
  return "$rc"
}

# check <stdout> <expected exit> <actual exit> [<expected status>]
check() {
  python3 - "$@" "$contract" <<'PY'
import json, re, sys
out, want, got, status, contract = sys.argv[1], int(sys.argv[2]), int(sys.argv[3]), sys.argv[4], sys.argv[5]
raw = open(out).read()
lines = raw.splitlines()
if len(lines) != 1 or not raw.endswith("\n"):
    sys.exit(f"FAIL stdout must be exactly one line, got {len(lines)}: {raw!r}")
try:
    summary = json.loads(lines[0])
except Exception as e:
    sys.exit(f"FAIL stdout is not JSON: {e}: {raw!r}")
m = re.search(r"summary_schema:\s*\n\s*required:((?:\s*- \w+)+|\s*\[.*?\])", open(contract).read(), re.S)
required = re.findall(r"\w+", m.group(1)) if m else ["tool", "version", "status", "exit"]
missing = [k for k in required if k not in summary]
if missing:
    sys.exit(f"FAIL summary lacks keys {missing}: {summary}")
if got != want:
    sys.exit(f"FAIL exit {got}, want {want}: {summary}")
if summary.get("exit") != got:
    sys.exit(f"FAIL summary.exit {summary.get('exit')} != process exit {got}")
if status and summary.get("status") != status:
    sys.exit(f"FAIL status {summary.get('status')!r}, want {status!r}")
print(json.dumps({k: summary[k] for k in ("status", "inputs", "processed", "skipped", "failed", "exit") if k in summary}))
PY
}

if [[ -z "${GODFIR_BIN:-}" ]]; then
  IMAGE="${IMAGE:-contract-test/$tool:latest}"
  if [[ -z "${IMAGE_PREBUILT:-}" && "$IMAGE" == contract-test/* ]]; then
    # Build context mirrors build-all.sh: Shape B / harden.yml tools build from
    # the repo root, Shape A Go tools from their own directory.
    ctx="$tool_dir"
    grep -qE 'COPY[[:space:]]+hardening/|harden\.yml' "$tool_dir/Dockerfile" && ctx="$(dirname "$tool_dir")"
    echo "== building $IMAGE (context $(basename "$ctx"))"
    docker build -q -t "$IMAGE" -f "$tool_dir/Dockerfile" "$ctx" >/dev/null
  fi
fi

envfile="$scratch/env"
if [[ -n "${GODFIR_BIN:-}" ]]; then
  printf '%s_INPUT_DIR=%s\n%s_OUT_DIR=%s\n%s_WORK_DIR=%s\n' "$prefix" "$input" "$prefix" "$output" "$prefix" "$work" >"$envfile"
else
  printf '%s_INPUT_DIR=/input\n%s_OUT_DIR=/output\n%s_WORK_DIR=/work\n' "$prefix" "$prefix" "$prefix" >"$envfile"
fi
printf '%s_FORCE=0\n%s_LOG_LEVEL=info\n' "$prefix" "$prefix" >>"$envfile"

echo "== 1. batch run over $items fixture file(s), expect exit $expect"
rc=0
run "$envfile" "$scratch/out1" "$scratch/err1" || rc=$?
check "$scratch/out1" "$expect" "$rc" "" || {
  cat "$scratch/err1" >&2; exit 1
}
before="$(cd "$output" && find . -type f | sort)"

echo "== 2. rerun: idempotent"
rc=0
run "$envfile" "$scratch/out2" "$scratch/err2" || rc=$?
check "$scratch/out2" "$expect" "$rc" "" || {
  cat "$scratch/err2" >&2; exit 1
}
after="$(cd "$output" && find . -type f | sort)"
[[ "$before" == "$after" ]] || {
  echo "FAIL rerun changed the output tree" >&2
  diff <(echo "$before") <(echo "$after") >&2; exit 1
}
if [[ "$expect" -eq 0 ]]; then
  python3 - "$scratch/out2" <<'PY' || exit 1
import json, sys
s = json.load(open(sys.argv[1]))
if s["skipped"] != s["inputs"] or s["processed"] != 0:
    sys.exit(f"FAIL rerun must skip every item: {s}")
PY
fi

echo "== 3. bad environment: missing input mount, expect exit 2"
sed "s|^${prefix}_INPUT_DIR=.*|${prefix}_INPUT_DIR=/does-not-exist|" "$envfile" >"$scratch/env-bad"
rc=0
run "$scratch/env-bad" "$scratch/out3" "$scratch/err3" || rc=$?
check "$scratch/out3" 2 "$rc" "config_error" || {
  cat "$scratch/err3" >&2; exit 1
}

echo "== 4. the records of the disk image and of the collection"
python3 - "$output" <<'PY' || exit 1
import json, os, sys
root, want = sys.argv[1], {"disk01": "disk", "uac-web01-linux-20261022093000": "[root]"}
if sorted(os.listdir(root)) != sorted(want):
    sys.exit(f"FAIL items {sorted(os.listdir(root))}")
for item, volume in want.items():
    rows = [json.loads(line) for line in open(os.path.join(root, item, "slopmop.jsonl"))]
    of = lambda kind: [r[kind] for r in rows if r["class"] == kind]
    if [i["intent"] for i in of("intent")] != ["i1042"]:
        sys.exit(f"FAIL {item}: intents {of('intent')}")
    found = {f["finding"] for f in of("finding")}
    if not {"AccountCreation", "ShellDownloadAndExecute"} <= found:
        sys.exit(f"FAIL {item}: findings {sorted(found)}")
    if {f["volume"] for f in of("file")} != {volume}:
        sys.exit(f"FAIL {item}: files of {of('file')}")
    # the collector's own hash list is no trace of the agent
    if "SHA1" in found:
        sys.exit(f"FAIL {item}: read what the collector wrote")
    if not os.path.getsize(os.path.join(root, item, "report.html")):
        sys.exit(f"FAIL {item}: no report")
PY

echo "== 5. one image never stands for another: one name twice, then an image replaced"
mkdir "$input/clean" && echo 'Buy milk.' >"$input/clean/shopping.txt"
tar -C "$input" -cf "$scratch/clean.tar" --transform 's,^clean,[root],' clean && rm -r "$input/clean"
# a second item called disk01, and nothing of the first in it
cp "$scratch/clean.tar" "$input/disk01.tar" && chmod a+r "$input/disk01.tar"
rc=0
run "$envfile" "$scratch/out5" "$scratch/err5" || rc=$?
check "$scratch/out5" 0 "$rc" "ok"
# the image itself replaced: its folder holds the new one alone
cp "$scratch/clean.tar" "$input/uac-web01-linux-20261022093000.tar.gz"
rc=0
run "$envfile" "$scratch/out6" "$scratch/err6" || rc=$?
check "$scratch/out6" 0 "$rc" "ok"
python3 - "$output" "$scratch/out5" "$scratch/out6" <<'PY' || exit 1
import json, os, re, sys
root, second, replaced = sys.argv[1], *(json.load(open(p)) for p in sys.argv[2:])
if (second["processed"], second["skipped"]) != (1, 2) or (replaced["processed"], replaced["skipped"]) != (1, 2):
    sys.exit(f"FAIL read again: {second}, {replaced}")
held = {}
for item in os.listdir(root):
    text = b"".join(open(os.path.join(root, item, f), "rb").read() for f in os.listdir(os.path.join(root, item)))
    run = json.loads(open(os.path.join(root, item, "slopmop.jsonl")).readline())["run"]
    held[run["item"]] = (item, b"203.0.113.9" in text)
other = held["disk01.tar"][0]
if len(held) != 3 or held["disk01.img"] != ("disk01", True) or not re.fullmatch(r"disk01-[0-9a-f]{8}", other):
    sys.exit(f"FAIL folders: {held}")
if held["disk01.tar"][1] or held["uac-web01-linux-20261022093000.tar.gz"] != ("uac-web01-linux-20261022093000", False):
    sys.exit(f"FAIL results of another image: {held}")
PY

echo "PASS $tool contract test"
