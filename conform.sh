#!/usr/bin/env bash
# ==============================================================================
# conform.sh — check ONE tool directory against the GoDFIR-toolz Container
# Framework white paper (layout + standards).
#
# Static by default (no docker build): validates the directory tree, the
# Dockerfile's declared standards, contract.yml, and name/label consistency.
# With --build it additionally builds the image and verifies the built artifact
# (USER, labels, /etc/dfir-hardened vs the actual filesystem) — a local
# pre-flight for the CI release gate.
#
# This encodes the white paper's MUST-rules:
#   02 tool directory structure · 03 environment contract · 05 hardening standard
#
# Dependencies: bash; python3 for contract.yml (full checks need PyYAML, else a
# reduced key-presence check); docker only for --build.
#
# Usage:
#   conform.sh [options] <tool-dir>
#
# Options:
#   --build              also build the image and run built-artifact checks
#   --schema FILE        contract JSON-schema (default: <repo>/hardening/contract.schema.yml)
#   --images-yml FILE    inventory for name/ref consistency (default: <repo>/images.yml)
#   --strict             treat WARN as FAIL for the exit code
#   -q, --quiet          print only the summary and failures
#   -h, --help
#
# Exit: 0 conformant · 1 non-conformant (one or more FAIL; also WARN under
#       --strict) · 2 usage / environment error.
# ==============================================================================
set -o pipefail

# ---- styling -----------------------------------------------------------------
if [[ -t 1 && -z "${NO_COLOR:-}" && "${TERM:-dumb}" != dumb ]]; then
  C_RST=$'\033[0m'
  C_B=$'\033[1m'
  C_OK=$'\033[38;5;172m'
  C_WARN=$'\033[38;5;173m'
  C_ERR=$'\033[38;5;167m'
else C_RST='' C_B='' C_OK='' C_WARN='' C_ERR=''; fi

QUIET=false
STRICT=false
DO_BUILD=false
SCHEMA=""
IMAGES_YML=""
TOOL_DIR=""
die() {
  printf '%serror:%s %s\n' "$C_ERR" "$C_RST" "$*" >&2; exit 2
}
usage() {
  awk 'NR > 1 { if (!/^#/) exit; sub(/^# ?/, ""); print }' "$0"; exit "${1:-2}"
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --build)
      DO_BUILD=true; shift
      ;;
    --schema)
      SCHEMA="${2:?}"; shift 2
      ;;
    --images-yml)
      IMAGES_YML="${2:?}"; shift 2
      ;;
    --strict)
      STRICT=true; shift
      ;;
    -q | --quiet)
      QUIET=true; shift
      ;;
    -h | --help) usage 0 ;;
    -*) die "unknown option: $1 (see --help)" ;;
    *)
      [[ -z "$TOOL_DIR" ]] || die "unexpected arg: $1"
      TOOL_DIR="$1"; shift
      ;;
  esac
done
[[ -n "$TOOL_DIR" ]] || usage 2
[[ -d "$TOOL_DIR" ]] || die "not a directory: $TOOL_DIR"

TOOL_DIR="$(cd "$TOOL_DIR" && pwd)"
TOOL="$(basename "$TOOL_DIR")"
REPO_ROOT="$(dirname "$TOOL_DIR")"
PREFIX="$(printf '%s' "$TOOL" | tr '[:lower:]-' '[:upper:]_')"
DF="$TOOL_DIR/Dockerfile"
CONTRACT="$TOOL_DIR/contract.yml"
SCHEMA="${SCHEMA:-$REPO_ROOT/hardening/contract.schema.yml}"
IMAGES_YML="${IMAGES_YML:-$REPO_ROOT/images.yml}"

# ---- reporters ---------------------------------------------------------------
pass=0
warn=0
fail=0
_p() {
  ((pass++))
  [[ "$QUIET" == true ]] || printf '  %sPASS%s %s\n' "$C_OK" "$C_RST" "$*"
}
_w() {
  ((warn++))
  printf '  %sWARN%s %s\n' "$C_WARN" "$C_RST" "$*"
}
_f() {
  ((fail++))
  printf '  %sFAIL%s %s\n' "$C_ERR" "$C_RST" "$*"
}
section() { [[ "$QUIET" == true ]] || printf '%s%s%s\n' "$C_B" "$*" "$C_RST"; }
have() { command -v "$1" >/dev/null 2>&1; }
dfgrep() { grep -Eq "$1" "$DF" 2>/dev/null; } # test a pattern in the Dockerfile

printf '%sconform:%s %s  (tool=%s, prefix=%s_)\n\n' "$C_B" "$C_RST" "$TOOL_DIR" "$TOOL" "$PREFIX"

# ---- 1. directory structure (white paper 02) ---------------------------------
section "directory structure (02)"
if [[ -f "$DF" ]]; then _p "Dockerfile present"; else _f "Dockerfile missing (MUST)"; fi
if [[ -f "$CONTRACT" ]]; then _p "contract.yml present"; else _f "contract.yml missing (MUST)"; fi
if [[ -f "$TOOL_DIR/README.md" ]]; then _p "README.md present"; else _f "README.md missing (MUST)"; fi
if [[ -d "$TOOL_DIR/test" ]]; then
  _p "test/ present"
  if [[ -d "$TOOL_DIR/test/fixtures" ]]; then
    _p "test/fixtures/ present"
  else _w "test/fixtures/ missing (a deterministic generator is allowed instead)"; fi
  if compgen -G "$TOOL_DIR/test/contract_test.*" >/dev/null; then
    _p "test/contract_test.* present"
  else _f "test/contract_test.* missing (MUST)"; fi
else
  _f "test/ missing (MUST)"
fi
if [[ -f "$TOOL_DIR/.gitignore" ]]; then _p ".gitignore present"; else _w ".gitignore missing (SHOULD)"; fi

# Go tool? (has go.mod, or any .go source)
IS_GO=false
if [[ -f "$TOOL_DIR/go.mod" ]] || compgen -G "$TOOL_DIR/*.go" >/dev/null; then IS_GO=true; fi
if [[ "$IS_GO" == true ]]; then
  section "Go tool files (02)"
  if [[ -f "$TOOL_DIR/go.mod" ]]; then _p "go.mod present"; else _f "go.mod missing (MUST for Go tools)"; fi
  if [[ -f "$TOOL_DIR/go.sum" ]]; then _p "go.sum present"; else _f "go.sum missing (MUST for Go tools)"; fi
  if compgen -G "$TOOL_DIR/*_test.go" >/dev/null; then
    _p "*_test.go present"
  else _f "*_test.go missing (MUST for Go tools)"; fi
fi

# ---- 2. Dockerfile standards (white paper 05) --------------------------------
if [[ -f "$DF" ]]; then
  section "Dockerfile standards (05)"
  if grep -Eq '^#\s*syntax=docker/dockerfile:1' < <(head -n 3 "$DF"); then
    _p "syntax directive (# syntax=docker/dockerfile:1)"
  else _f "missing '# syntax=docker/dockerfile:1' on line 1 (MUST)"; fi
  # An image from outside is <image>:<tag>, in a FROM, an ARG or the syntax.
  if loose="$(grep -nE '^(#[[:space:]]*syntax=|ARG [A-Z_]+=|FROM )[a-z0-9./_-]+:[A-Za-z0-9._-]+([[:space:]]|$)' "$DF")"; then
    _f "an image without its digest (MUST be <image>:<tag>@sha256:<digest>): $(cut -d: -f1 <<<"$loose" | paste -sd ' ' | sed 's/^/line /')"
  else _p "every image from outside has its digest"; fi

  # FROM analysis: multi-stage + final stage is scratch
  mapfile -t FROMS < <(grep -iE '^[[:space:]]*FROM[[:space:]]' "$DF" | awk '{print $2}')
  if ((${#FROMS[@]} >= 2)); then
    _p "multi-stage (${#FROMS[@]} FROM stages)"
  else _f "not multi-stage (need builder + minimal final stage) (MUST)"; fi
  if [[ "${FROMS[-1]:-}" == "scratch" ]]; then
    _p "final stage is FROM scratch (distroless)"
  else _f "final stage is '${FROMS[-1]:-<none>}', not scratch (MUST be distroless)"; fi

  # USER 2000:2000 (literal, or ARG-defaulted)
  if dfgrep '^[[:space:]]*USER[[:space:]]+2000:2000'; then
    _p "USER 2000:2000"
  elif dfgrep '^[[:space:]]*USER[[:space:]]+\$\{DFIR_UID\}:\$\{DFIR_GID\}' \
    && dfgrep '^[[:space:]]*ARG[[:space:]]+DFIR_UID=2000' \
    && dfgrep '^[[:space:]]*ARG[[:space:]]+DFIR_GID=2000'; then
    _p "USER \${DFIR_UID}:\${DFIR_GID} with 2000:2000 defaults"
  else
    _f "no USER resolving to 2000:2000 (MUST — nonroot fixed identity)"
  fi

  if dfgrep '^[[:space:]]*ENTRYPOINT'; then _p "ENTRYPOINT present"; else _f "ENTRYPOINT missing (MUST)"; fi

  if dfgrep 'RUN[[:space:]].*--version' || dfgrep '\$\?[[:space:]]*-eq[[:space:]]*1'; then
    _p "build-stage sanity gate (--version / usage-exit)"
  else _w "no obvious build-stage sanity gate (RUN /<tool> --version) (MUST — heuristic)"; fi

  if dfgrep '/etc/dfir-hardened'; then
    _p "/etc/dfir-hardened declaration in Dockerfile"
  else _w "/etc/dfir-hardened not in Dockerfile (Shape B writes it via harden.yml; verify with --build)"; fi

  section "required labels (05.7)"
  # always-in-Dockerfile labels
  for L in org.opencontainers.image.title \
    org.opencontainers.image.description \
    org.opencontainers.image.source \
    com.get-sybers.tool com.get-sybers.contract; do
    if dfgrep "$L"; then _p "label $L"; else _f "label $L missing (MUST)"; fi
  done
  if dfgrep 'com\.get-sybers\.hardened="?true"?'; then
    _p 'label com.get-sybers.hardened="true"'
  else _f 'label com.get-sybers.hardened="true" missing (MUST — the trust anchor)'; fi
  # release-stamped labels: may be injected at build; warn if absent statically
  for L in org.opencontainers.image.licenses \
    org.opencontainers.image.version \
    org.opencontainers.image.revision \
    com.get-sybers.godfir-release; do
    if dfgrep "$L"; then
      _p "label $L"
    else _w "label $L not in Dockerfile (release-stamped? verify with --build)"; fi
  done

  # com.get-sybers.tool value == directory name
  lbl_tool="$(grep -oE 'com\.get-sybers\.tool="?[^"[:space:]]+' "$DF" | head -1 | sed -E 's/.*tool="?//')"
  if [[ -n "$lbl_tool" ]]; then
    if [[ "$lbl_tool" == "$TOOL" ]]; then
      _p "com.get-sybers.tool == directory ($TOOL)"
    else _f "com.get-sybers.tool='$lbl_tool' != directory '$TOOL' (MUST match)"; fi
  fi
fi

# ---- 3. engine-ref (05.7) — only for engine-built images ---------------------
IS_ENGINE=false
if [[ -f "$IMAGES_YML" ]] && grep -Eq "name:[[:space:]]*$TOOL\b" "$IMAGES_YML" 2>/dev/null; then
  # crude: an entry with a `ref:` near this name is engine-built
  if grep -q yes < <(awk -v t="$TOOL" '
        $0 ~ ("name:[[:space:]]*"t"([[:space:]]|$|#)") {f=1; next}
        f && /name:[[:space:]]*/ {f=0}
        f && /ref:[[:space:]]*/ {print "yes"; exit}' "$IMAGES_YML"); then
    IS_ENGINE=true
  fi
fi
if [[ "$IS_ENGINE" == true && -f "$DF" ]]; then
  section "engine image (05.7)"
  if dfgrep 'com\.get-sybers\.engine-ref'; then
    _p "label com.get-sybers.engine-ref (engine-built image)"
  else _w "engine image lacks com.get-sybers.engine-ref label (MUST for engine images; may be build-stamped)"; fi
fi

# ---- 4. contract.yml (white paper 03) ----------------------------------------
if [[ -f "$CONTRACT" ]]; then
  section "contract.yml (03)"
  while IFS=$'\t' read -r st msg; do
    case "$st" in PASS) _p "$msg" ;; WARN) _w "$msg" ;; FAIL) _f "$msg" ;; *) ;; esac
  done < <(python3 - "$CONTRACT" "$TOOL" "$PREFIX" <<'PY'
import sys, re
path, tool, prefix = sys.argv[1], sys.argv[2], sys.argv[3]
def out(s, m): print(f"{s}\t{m}")
raw = open(path).read()
data = None
try:
    import yaml
    data = yaml.safe_load(raw)
except ModuleNotFoundError:
    out("WARN", "PyYAML not installed — reduced checks (top-level keys only); install pyyaml for full validation")
except Exception as e:
    out("FAIL", f"contract.yml is not valid YAML: {e}")
    sys.exit(0)

REQUIRED_TOP = ["tool","image","entrypoint","env","mounts","exit_codes","summary_schema"]
if data is None:
    # reduced: key presence by regex
    present = set(re.findall(r'(?m)^([a-z_]+):', raw))
    for k in REQUIRED_TOP:
        out("PASS" if k in present else "FAIL", f"top-level key '{k}'" + ("" if k in present else " missing (MUST)"))
    m = re.search(r'(?m)^tool:\s*(\S+)', raw)
    if m and m.group(1) != tool:
        out("FAIL", f"tool: '{m.group(1)}' != directory '{tool}' (MUST match)")
    sys.exit(0)

if not isinstance(data, dict):
    out("FAIL", "contract.yml top level is not a mapping"); sys.exit(0)
for k in REQUIRED_TOP:
    out("PASS" if k in data else "FAIL", f"top-level key '{k}'" + ("" if k in data else " missing (MUST)"))

if data.get("tool") != tool:
    out("FAIL", f"tool: '{data.get('tool')}' != directory '{tool}' (MUST match)")
else:
    out("PASS", f"tool == directory ({tool})")

img = str(data.get("image",""))
if img and f"/{tool}:" not in img and not img.endswith(f"/{tool}"):
    out("WARN", f"image '{img}' does not reference tool '{tool}'")

ep = data.get("entrypoint")
if ep in ("self-orchestrating","multi-tool","argv"):
    out("PASS", f"entrypoint: {ep}")
else:
    out("FAIL", f"entrypoint '{ep}' invalid (self-orchestrating|multi-tool|argv)")

env = data.get("env") or {}
if isinstance(env, dict):
    bad = [k for k in env if not str(k).startswith(prefix + "_")]
    if bad:
        out("WARN", f"env vars not prefixed {prefix}_: {', '.join(bad[:6])}" + (" …" if len(bad)>6 else ""))
    else:
        out("PASS", f"all env vars prefixed {prefix}_")

mounts = data.get("mounts") or []
if isinstance(mounts, list) and mounts:
    ro  = [m for m in mounts if str(m.get("mode"))=="ro"]
    outp= [m for m in mounts if str(m.get("mode"))=="rw" and m.get("required") is True]
    out("PASS" if ro else "WARN", "read-only input mount declared" if ro else "no ro input mount declared")
    out("PASS" if outp else "FAIL", "required rw output mount declared" if outp else "no required rw output mount (MUST)")
else:
    out("FAIL", "mounts missing or empty (MUST)")

ec = data.get("exit_codes") or {}
keys = set(str(k) for k in ec) if isinstance(ec, dict) else set()
miss = [c for c in ("0","1","2") if c not in keys]
out("PASS" if not miss else "WARN", "exit_codes cover 0/1/2" if not miss else f"exit_codes missing {miss}")

ss = data.get("summary_schema") or {}
req = ss.get("required") if isinstance(ss, dict) else None
base = {"tool","version","status","exit"}
if isinstance(req, list) and base.issubset(set(req)):
    out("PASS", "summary_schema.required covers tool/version/status/exit")
else:
    out("WARN", "summary_schema.required should include tool, version, status, exit")
PY
  )

  # schema validation (only if schema + a validator exist)
  if [[ -f "$SCHEMA" ]]; then
    if python3 -c 'import jsonschema,yaml' 2>/dev/null; then
      # The contract is validated as JSON: the YAML round-trips through json
      # so integer keys (exit_codes: {0: success, …}) become the string keys
      # the schema describes.
      if python3 - "$CONTRACT" "$SCHEMA" <<'PY' 2>/dev/null
import sys, json, yaml, jsonschema
c = json.loads(json.dumps(yaml.safe_load(open(sys.argv[1]))))
s = yaml.safe_load(open(sys.argv[2]))
jsonschema.validate(c, s)
PY
      then
        _p "contract.yml validates against $(basename "$SCHEMA")"
      else _f "contract.yml fails schema $(basename "$SCHEMA")"; fi
    else
      _w "contract.schema.yml present but python jsonschema/yaml not installed — schema check skipped"
    fi
  else
    _w "hardening/contract.schema.yml not found — schema check skipped (MUST ADD per 02.2)"
  fi
fi

# ---- 5. README ↔ contract drift (03/06.5) ------------------------------------
if [[ -f "$TOOL_DIR/README.md" && -f "$CONTRACT" ]]; then
  section "README ↔ contract (06.5)"
  # 06.5 asserts README ↔ contract agreement on variables and exit codes; both
  # are FAILs, since a README that omits or contradicts the contract misleads.
  missing=()
  while read -r v; do [[ -n "$v" ]] && ! grep -q "$v" "$TOOL_DIR/README.md" && missing+=("$v"); done \
    < <(grep -oE "^[[:space:]]+${PREFIX}_[A-Z0-9_]+" "$CONTRACT" | tr -d ' ')
  if ((${#missing[@]} == 0)); then
    _p "README mentions every contract env var"
  else _f "README omits contract env vars: ${missing[*]} (06.5)"; fi

  # Exit codes: every code the contract declares must be a row of the README's
  # "Exit codes" table, and the table must not carry a code the contract does
  # not declare. The contract's codes come from PyYAML when present, else from
  # the text of the mapping, in flow or in block form; the README rows are
  # `| <code> | …` lines under the "Exit codes" heading (the whole file when
  # there is no such heading).
  mapfile -t c_codes < <(python3 - "$CONTRACT" <<'PY'
import re, sys
raw = open(sys.argv[1]).read()
codes = None
try:
    import yaml
    ec = (yaml.safe_load(raw) or {}).get("exit_codes") or {}
    codes = sorted(str(k) for k in ec)
except ModuleNotFoundError:
    m = re.search(r"(?m)^exit_codes:\s*\{(.*)\}", raw)
    if m:
        codes = sorted(re.findall(r"(?:^|[{,])\s*\"?(\d+)\"?\s*:", m.group(1)))
    else:
        m = re.search(r"(?m)^exit_codes:[ \t]*\n((?:[ \t]+\S.*\n?)+)", raw)
        codes = sorted(re.findall(r"(?m)^[ \t]+\"?(\d+)\"?\s*:", m.group(1))) if m else []
print("\n".join(codes))
PY
  )
  mapfile -t r_codes < <(awk '
        /^#+[[:space:]]/ { insec = ($0 ~ /[Ee]xit codes/); next }
        insec && /^\|[[:space:]]*`?[0-9]+`?[[:space:]]*\|/ { print }
    ' "$TOOL_DIR/README.md" | sed -E "s/^\|[[:space:]]*\`?([0-9]+)\`?.*/\1/" | sort -u)
  if ((${#r_codes[@]} == 0)); then
    mapfile -t r_codes < <(grep -E "^\|[[:space:]]*\`?[0-9]+\`?[[:space:]]*\|" "$TOOL_DIR/README.md" \
      | sed -E "s/^\|[[:space:]]*\`?([0-9]+)\`?.*/\1/" | sort -u)
  fi
  if ((${#c_codes[@]} == 0)); then
    _f "contract declares no exit_codes (06.5)"
  elif ((${#r_codes[@]} == 0)); then
    _f "README has no exit-code table (a '| <code> | …' row per contract code) (06.5)"
  else
    undoc=()
    undecl=()
    for c in "${c_codes[@]}"; do [[ " ${r_codes[*]} " == *" $c "* ]] || undoc+=("$c"); done
    for c in "${r_codes[@]}"; do [[ " ${c_codes[*]} " == *" $c "* ]] || undecl+=("$c"); done
    if ((${#undoc[@]} == 0 && ${#undecl[@]} == 0)); then
      _p "README exit-code table matches contract exit_codes (${c_codes[*]})"
    else
      ((${#undoc[@]})) && _f "README omits contract exit codes: ${undoc[*]} (06.5)"
      ((${#undecl[@]})) && _f "README documents exit codes the contract does not declare: ${undecl[*]} (06.5)"
    fi
  fi
fi

# ---- 6. optional --build deep checks (06.2–06.4) -----------------------------
if [[ "$DO_BUILD" == true ]]; then
  section "built-image checks (--build; 06.2–06.4)"
  if ! have docker; then _f "docker not available for --build"; else
    # Build context mirrors the build convention (images.yml, build-all.sh):
    # a tool whose inventory entry names a `context` builds from it (its own
    # directory: COPY go.mod go.sum ./), every other tool from the submodule
    # root (it COPYs hardening/harden.yml, or a sibling module — gomount/,
    # pinfo/ — or itself by name). Without a readable inventory the
    # Dockerfile decides: a root-relative COPY means the root.
    CTX="$TOOL_DIR"
    if [[ -f "$IMAGES_YML" ]] && have python3; then
      ctx_from_yml="$(python3 - "$IMAGES_YML" "$TOOL" 2>/dev/null <<'PY'
import sys
try:
    import yaml
except ImportError:
    sys.exit(3)
doc = yaml.safe_load(open(sys.argv[1])) or {}
for img in doc.get("images") or []:
    if img.get("name") == sys.argv[2]:
        print(img.get("context") or "")
        sys.exit(0)
sys.exit(4)
PY
      )"
      rc=$?
      if [[ $rc -eq 0 ]]; then
        [[ -n "$ctx_from_yml" ]] && CTX="$REPO_ROOT/$ctx_from_yml" || CTX="$REPO_ROOT"
      elif grep -qE "COPY[[:space:]]+(hardening/|gomount/|pinfo/|$TOOL/)|harden\.yml" "$DF"; then CTX="$REPO_ROOT"; fi
    elif grep -qE "COPY[[:space:]]+(hardening/|gomount/|pinfo/|$TOOL/)|harden\.yml" "$DF"; then CTX="$REPO_ROOT"; fi
    IMG="conform-check/$TOOL:latest"
    if docker build -q -t "$IMG" -f "$DF" \
      --build-arg DFIR_UID=2000 --build-arg DFIR_GID=2000 "$CTX" >/dev/null 2>"$TOOL_DIR/.conform-build.log"; then
      _p "image builds (context: $(basename "$CTX"))"
      usr="$(docker image inspect -f '{{.Config.User}}' "$IMG" 2>/dev/null)"
      if [[ "$usr" == "2000:2000" ]]; then _p "built USER == 2000:2000"; else _f "built USER='$usr' != 2000:2000"; fi
      hardened="$(docker image inspect -f '{{index .Config.Labels "com.get-sybers.hardened"}}' "$IMG" 2>/dev/null)"
      if [[ "$hardened" == "true" ]]; then
        _p "built label com.get-sybers.hardened=true"
      else _f "built label com.get-sybers.hardened='$hardened' (06.2)"; fi
      # version-bearing labels required by the gate (06.2)
      for L in org.opencontainers.image.version org.opencontainers.image.revision \
        com.get-sybers.godfir-release com.get-sybers.contract; do
        v="$(docker image inspect -f "{{index .Config.Labels \"$L\"}}" "$IMG" 2>/dev/null)"
        if [[ -n "$v" && "$v" != "<no value>" ]]; then
          _p "built label $L=$v"
        else _f "built label $L missing/empty (06.2)"; fi
      done
      # filesystem surface scan (06.3) cross-checked against /etc/dfir-hardened (06.4)
      cid="$(docker create "$IMG" __conform__ 2>/dev/null)"
      if [[ -n "$cid" ]]; then
        fs="$(docker export "$cid" 2>/dev/null | tar -t 2>/dev/null)"
        decl=""
        if grep -q '^etc/dfir-hardened$' <<<"$fs"; then
          decl="$(docker export "$cid" 2>/dev/null | tar -xO etc/dfir-hardened 2>/dev/null)"
        fi
        docker rm -f "$cid" >/dev/null 2>&1
        if grep -qE '(^|/)(usr/)?bin/(apt-get|dpkg|sudo)$' <<<"$fs"; then
          _f "removed surface present (apt-get/dpkg/sudo) (06.3)"
        else _p "no apt-get/dpkg/sudo"; fi
        if grep -qE '(^|/)(usr/)?bin/pip[0-9.]*$' <<<"$fs"; then _f "pip present (06.3)"; else _p "no pip"; fi
        if grep -qE '/ansible([-/]|$)' <<<"$fs"; then
          _f "ansible present in runtime image (06.3)"
        else _p "no ansible in runtime"; fi
        if [[ -n "$decl" ]]; then
          _p "/etc/dfir-hardened present"
        else _w "/etc/dfir-hardened not found in image"; fi
        if grep -q 'shell=false' <<<"$decl"; then
          if grep -qE '(^|/)bin/(sh|bash|dash)$' <<<"$fs"; then
            _f "declares shell=false but a shell is present (06.4)"
          else _p "shell=false matches filesystem"; fi
        fi
        if grep -q 'python=false' <<<"$decl"; then
          if grep -qE '(^|/)bin/python3(\.[0-9]+)?$' <<<"$fs"; then
            _f "declares python=false but python is present (06.4)"
          else _p "python=false matches filesystem"; fi
        fi
      fi
      docker image rm -f "$IMG" >/dev/null 2>&1
      rm -f "$TOOL_DIR/.conform-build.log"
    else
      _f "image build FAILED (see $TOOL_DIR/.conform-build.log)"
    fi
  fi
fi

# ---- 7. shipped Ansible data in sync (get_sybers.godfir_run) ------------------
# The godfir_run lanes each ship their tool's contract.yml, and godfir_images
# ships images.yml, so the collection is self-contained when installed by a
# consumer. Guard against silent drift from the repo-root source of truth.
section "7. shipped Ansible data (get_sybers.godfir_run)"
_gr_roles="$REPO_ROOT/ansible_collections/get_sybers/godfir_run/roles"
_sha() { sha256sum <"$1" | cut -d' ' -f1; }
_lane_contract="$_gr_roles/godfir_$TOOL/files/contract.yml"
if [[ -f "$_lane_contract" ]]; then
  if [[ -f "$TOOL_DIR/contract.yml" ]] && [[ "$(_sha "$_lane_contract")" == "$(_sha "$TOOL_DIR/contract.yml")" ]]; then
    _p "godfir_$TOOL ships contract.yml in sync with $TOOL/contract.yml"
  else
    _f "godfir_$TOOL/files/contract.yml differs from $TOOL/contract.yml — re-copy (cp $TOOL/contract.yml $_lane_contract)"
  fi
fi
_bundled_images="$_gr_roles/godfir_images/files/images.yml"
if [[ -f "$_bundled_images" && -f "$IMAGES_YML" ]]; then
  if [[ "$(_sha "$_bundled_images")" == "$(_sha "$IMAGES_YML")" ]]; then
    _p "godfir_images ships images.yml in sync with the manifest"
  else
    _f "godfir_images/files/images.yml differs from $IMAGES_YML — re-copy (cp $IMAGES_YML $_bundled_images)"
  fi
fi

# ---- summary -----------------------------------------------------------------
printf '\n%ssummary%s  %sPASS %d%s  %sWARN %d%s  %sFAIL %d%s\n' \
  "$C_B" "$C_RST" "$C_OK" "$pass" "$C_RST" "$C_WARN" "$warn" "$C_RST" "$C_ERR" "$fail" "$C_RST"
rc=0
if ((fail > 0)); then
  rc=1
elif [[ "$STRICT" == true && $warn -gt 0 ]]; then rc=1; fi
if ((rc == 0)); then
  printf '%s%s conforms%s\n' "$C_OK" "$TOOL" "$C_RST"
else printf '%s%s does NOT conform%s\n' "$C_ERR" "$TOOL" "$C_RST"; fi
exit "$rc"
