package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// stub writes an executable shell script and returns its path.
func stub(t *testing.T, name, body string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, []byte("#!/bin/sh\n"+body), 0o755); err != nil {
		t.Fatal(err)
	}
	return p
}

// shQuote single-quotes s for a POSIX shell, so a path with spaces or other
// metacharacters survives inside a stub script.
func shQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

func cfgFor(t *testing.T, prefix string, env map[string]string) *batchConfig {
	t.Helper()
	return &batchConfig{Tool: "signatures", Prefix: prefix, InputDir: env[prefix+"_INPUT_DIR"],
		WorkDir: t.TempDir(), Format: "json", LogLevel: logWarn,
		getenv: func(k string) string { return env[k] }}
}

func TestParseYaraOutput(t *testing.T) {
	text := "SUSP_Webshell [webshell,php] /scan/host/www/x.php\n" +
		"0x1a:$s1: <?php eval(\n" +
		"0x2f0:$s2: base64_decode\n" +
		"Plain_Rule /scan/host/bin/tool.exe\n" +
		"garbage-without-space\n"
	got := parseYaraOutput(strings.NewReader(text), "/scan")
	if len(got) != 2 {
		t.Fatalf("matches = %d, want 2: %+v", len(got), got)
	}
	if got[0].Rule != "SUSP_Webshell" || strings.Join(got[0].Tags, ",") != "webshell,php" || got[0].Target != "host/www/x.php" {
		t.Errorf("first match = %+v", got[0])
	}
	if len(got[0].Strings) != 2 || got[0].Strings[1].Name != "$s2" || got[0].Strings[1].Offset != "0x2f0" || got[0].Strings[1].Data != "base64_decode" {
		t.Errorf("strings = %+v", got[0].Strings)
	}
	if got[1].Rule != "Plain_Rule" || len(got[1].Tags) != 0 || len(got[1].Strings) != 0 {
		t.Errorf("second match = %+v", got[1])
	}
}

func TestYaraDiscoverAndProcess(t *testing.T) {
	in := t.TempDir()
	os.MkdirAll(filepath.Join(in, "hostA", "www"), 0o755)
	os.WriteFile(filepath.Join(in, "hostA", "www", "x.php"), []byte("<?php"), 0o644)
	os.WriteFile(filepath.Join(in, "loose.bin"), []byte("x"), 0o644)
	yaraBinary = stub(t, "yara", `printf 'Hit_Rule [t] %s/www/x.php\n0x0:$a: <?php\n' "$(eval echo \$$#)"`)
	env := map[string]string{"SIGNATURES_YARA_INPUT_DIR": in, "SIGNATURES_YARA_RULES": "/r.yar"}
	cfg := cfgFor(t, "SIGNATURES_YARA", env)
	items, err := discoverYara(cfg)
	if err != nil || len(items) != 2 {
		t.Fatalf("discover = %v, %v", items, err)
	}
	var out bytes.Buffer
	n, err := processYara(cfg, items[0], t.TempDir(), &out)
	if err != nil || n != 1 {
		t.Fatalf("process = %d, %v", n, err)
	}
	var m yaraMatch
	if err := json.Unmarshal(out.Bytes(), &m); err != nil || m.Rule != "Hit_Rule" || m.Target != "hostA/www/x.php" {
		t.Errorf("record = %+v (%v)", m, err)
	}
	yaraBinary = stub(t, "yara", "exit 1")
	if _, err := processYara(cfg, items[0], t.TempDir(), &bytes.Buffer{}); err == nil {
		t.Error("a failing yara must fail the item")
	}
}

func TestSuricataProcess(t *testing.T) {
	in := t.TempDir()
	os.WriteFile(filepath.Join(in, "a.pcap"), []byte("x"), 0o644)
	os.WriteFile(filepath.Join(in, "notes.txt"), []byte("x"), 0o644)
	env := map[string]string{"SIGNATURES_SURICATA_INPUT_DIR": in, "SIGNATURES_SURICATA_SET": "HOME_NET=[10.0.0.0/8],EXTERNAL_NET=any"}
	cfg := cfgFor(t, "SIGNATURES_SURICATA", env)
	items, err := discoverSuricata(cfg)
	if err != nil || len(items) != 1 {
		t.Fatalf("discover = %v, %v", items, err)
	}
	// the stub records its argv and writes two EVE lines into the -l dir
	suricataBinary = stub(t, "suricata", `l=""; while [ $# -gt 0 ]; do case "$1" in -l) l="$2";; esac; shift; done; echo "$@" > /dev/null; printf '{"event_type":"alert"}\n{"event_type":"flow"}\n' > "$l/eve.json"`)
	itemDir := t.TempDir()
	var idx bytes.Buffer
	n, err := processSuricata(cfg, items[0], itemDir, &idx)
	if err != nil || n != 2 {
		t.Fatalf("process = %d, %v", n, err)
	}
	if !strings.Contains(idx.String(), `"records":2`) {
		t.Errorf("index = %s", idx.String())
	}
}

func TestHayabusaDiscoverAndProcess(t *testing.T) {
	in := t.TempDir()
	os.MkdirAll(filepath.Join(in, "hostA", "logs"), 0o755)
	os.WriteFile(filepath.Join(in, "hostA", "logs", "Security.evtx"), []byte("x"), 0o644)
	os.MkdirAll(filepath.Join(in, "hostB"), 0o755) // no evtx: not an item
	env := map[string]string{"SIGNATURES_HAYABUSA_INPUT_DIR": in}
	cfg := cfgFor(t, "SIGNATURES_HAYABUSA", env)
	items, err := discoverHayabusa(cfg)
	if err != nil || len(items) != 1 || filepath.Base(items[0]) != "hostA" {
		t.Fatalf("discover = %v, %v", items, err)
	}
	hayabusaHome = t.TempDir()
	// the stub records its argv into a directory whose name carries a space,
	// so the quoted path must survive the shell
	argvDir := filepath.Join(t.TempDir(), "argv dir")
	if err := os.MkdirAll(argvDir, 0o755); err != nil {
		t.Fatal(err)
	}
	argvFile := filepath.Join(argvDir, "argv")
	hayabusaBinary = stub(t, "hayabusa", `printf '%s\n' "$@" > `+shQuote(argvFile)+`; o=""; while [ $# -gt 0 ]; do case "$1" in --output) o="$2";; esac; shift; done; printf '{"RuleTitle":"x"}\n' > "$o"`)
	var idx bytes.Buffer
	n, err := processHayabusa(cfg, items[0], t.TempDir(), &idx)
	if err != nil || n != 1 {
		t.Fatalf("process = %d, %v", n, err)
	}
	// the argv is hayabusa 4's dfir-timeline form; the pre-4.0 json-timeline
	// command and its --JSONL-output / --UTC spellings no longer exist
	raw, _ := os.ReadFile(argvFile)
	argv := strings.Split(strings.TrimSpace(string(raw)), "\n")
	if len(argv) == 0 || argv[0] != "dfir-timeline" {
		t.Fatalf("argv[0] = %q, want dfir-timeline (%v)", argv, argv)
	}
	line := " " + strings.Join(argv, " ") + " "
	for _, want := range []string{" --directory " + items[0] + " ", " --output-type jsonl ", " --profile verbose ",
		" --no-wizard ", " --utc ", " --quiet ", " --quiet-errors ", " --rules " + defaultHayabusaRules + " "} {
		if !strings.Contains(line, want) {
			t.Errorf("argv lacks %q: %s", strings.TrimSpace(want), line)
		}
	}
	for _, gone := range []string{"json-timeline", "--JSONL-output", " --UTC "} {
		if strings.Contains(line, gone) {
			t.Errorf("argv carries the removed %q: %s", strings.TrimSpace(gone), line)
		}
	}
	// no detections -> no output file from hayabusa -> an empty timeline, not a failure
	hayabusaBinary = stub(t, "hayabusa", "exit 0")
	itemDir := t.TempDir()
	if n, err := processHayabusa(cfg, items[0], itemDir, &bytes.Buffer{}); err != nil || n != 0 {
		t.Errorf("empty run = %d, %v", n, err)
	}
	if _, err := os.Stat(filepath.Join(itemDir, "timeline.jsonl")); err != nil {
		t.Errorf("empty timeline not materialised: %v", err)
	}
}

// TestHayabusaOnImage: a disk image directly under the input root is an item;
// its event logs are pulled by gomount (a stub here) into scratch, hayabusa
// runs over that directory, and the scratch is gone afterwards.
func TestHayabusaOnImage(t *testing.T) {
	in := t.TempDir()
	os.WriteFile(filepath.Join(in, "host.vmdk"), []byte("KDMV"), 0o644)
	os.WriteFile(filepath.Join(in, "host-flat.vmdk"), []byte("x"), 0o644) // a part, never an item
	env := map[string]string{"SIGNATURES_HAYABUSA_INPUT_DIR": in}
	cfg := cfgFor(t, "SIGNATURES_HAYABUSA", env)
	items, err := discoverHayabusa(cfg)
	if err != nil || len(items) != 1 || filepath.Base(items[0]) != "host.vmdk" {
		t.Fatalf("discover = %v, %v", items, err)
	}
	hayabusaHome = t.TempDir()
	gomountBinary = stub(t, "gomount", `o=""; while [ $# -gt 0 ]; do case "$1" in --out) o="$2"; shift;; esac; shift; done; mkdir -p "$o/Windows/System32/winevt/Logs"; printf 'x' > "$o/Windows/System32/winevt/Logs/Security.evtx"; echo '{"tool":"gomount"}'`)
	argvFile := filepath.Join(t.TempDir(), "argv")
	hayabusaBinary = stub(t, "hayabusa", `printf '%s\n' "$@" > `+shQuote(argvFile)+`; o=""; d=""; while [ $# -gt 0 ]; do case "$1" in --output) o="$2";; --directory) d="$2";; esac; shift; done; [ -f "$d/Windows/System32/winevt/Logs/Security.evtx" ] || exit 9; printf '{"RuleTitle":"x"}\n' > "$o"`)
	var idx bytes.Buffer
	n, err := processHayabusa(cfg, items[0], t.TempDir(), &idx)
	if err != nil || n != 1 {
		t.Fatalf("process on image = %d, %v", n, err)
	}
	raw, _ := os.ReadFile(argvFile)
	if !strings.Contains(string(raw), filepath.Join(cfg.WorkDir, "host.vmdk")) {
		t.Fatalf("hayabusa did not read the scratch tree: %s", raw)
	}
	if entries, _ := os.ReadDir(cfg.WorkDir); len(entries) != 0 {
		t.Fatalf("scratch left behind: %v", entries)
	}
	// an image with no event logs (a Linux or Mac disk) is an empty timeline,
	// not a failure, whether gomount matched nothing (exit 1) or pulled no
	// .evtx: hayabusa is not run at all (the real one exits 1 on a tree with
	// no .evtx, which failed every Linux image's item)
	hayabusaBinary = stub(t, "hayabusa", `echo '[ERROR] No .evtx files were found.' >&2; exit 1`)
	for name, gm := range map[string]string{
		"nothing matched": `exit 1`,
		"no evtx pulled":  `o=""; while [ $# -gt 0 ]; do case "$1" in --out) o="$2"; shift;; esac; shift; done; mkdir -p "$o/etc"; echo db01 > "$o/etc/hostname"`,
	} {
		gomountBinary = stub(t, "gomount", gm)
		itemDir := t.TempDir()
		var idx bytes.Buffer
		if n, err := processHayabusa(cfg, items[0], itemDir, &idx); err != nil || n != 0 {
			t.Errorf("%s: empty image = %d, %v", name, n, err)
		}
		if st, err := os.Stat(filepath.Join(itemDir, "timeline.jsonl")); err != nil || st.Size() != 0 {
			t.Errorf("%s: want an empty timeline.jsonl: %v", name, err)
		}
		if !strings.Contains(idx.String(), `"records":0`) {
			t.Errorf("%s: index = %s", name, idx.String())
		}
		if entries, _ := os.ReadDir(cfg.WorkDir); len(entries) != 0 {
			t.Errorf("%s: scratch left behind: %v", name, entries)
		}
	}
}

func TestScanPipe(t *testing.T) {
	in := t.TempDir()
	os.WriteFile(filepath.Join(in, "disk.E01"), []byte("x"), 0o644)
	os.WriteFile(filepath.Join(in, "disk.E02"), []byte("x"), 0o644) // a segment of disk.E01, not an item
	os.WriteFile(filepath.Join(in, "vm.qcow2"), []byte("x"), 0o644)
	os.WriteFile(filepath.Join(in, "vm-s001.vmdk"), []byte("x"), 0o644) // a split extent, not an item
	os.WriteFile(filepath.Join(in, "readme.md"), []byte("x"), 0o644)
	env := map[string]string{"SIGNATURES_SCAN_INPUT_DIR": in, "SIGNATURES_SCAN_FILTER": "*.exe"}
	cfg := cfgFor(t, "SIGNATURES_SCAN", env)
	items, err := discoverScan(cfg)
	if err != nil || len(items) != 2 || filepath.Base(items[0]) != "disk.E01" || filepath.Base(items[1]) != "vm.qcow2" {
		t.Fatalf("discover = %v, %v", items, err)
	}
	gomountBinary = stub(t, "gomount", `printf 'tar-bytes'`)
	goyaraBinary = stub(t, "goyara", `cat >/dev/null; printf '{"rule":"a"}\n{"rule":"b"}\n'`)
	var out bytes.Buffer
	n, err := processScan(cfg, items[0], t.TempDir(), &out)
	if err != nil || n != 2 {
		t.Fatalf("process = %d, %v (%s)", n, err, out.String())
	}
	goyaraBinary = stub(t, "goyara", `cat >/dev/null; printf '{"rule":"a"}\n'; exit 2`)
	if n, err := processScan(cfg, items[0], t.TempDir(), &bytes.Buffer{}); err != nil || n != 1 {
		t.Errorf("exit 2 must be a warning: %d, %v", n, err)
	}
	goyaraBinary = stub(t, "goyara", `cat >/dev/null; exit 1`)
	if _, err := processScan(cfg, items[0], t.TempDir(), &bytes.Buffer{}); err == nil {
		t.Error("goyara exit 1 must fail the item")
	}
	goyaraBinary = stub(t, "goyara", `cat >/dev/null; printf '{"rule":"a"}\n'`)
	gomountBinary = stub(t, "gomount", `printf 'tar-bytes'; exit 2`)
	if n, err := processScan(cfg, items[0], t.TempDir(), &bytes.Buffer{}); err != nil || n != 1 {
		t.Errorf("gomount exit 2 must be a warning that keeps the hits: %d, %v", n, err)
	}
	gomountBinary = stub(t, "gomount", `printf 'tar-bytes'; exit 1`)
	if _, err := processScan(cfg, items[0], t.TempDir(), &bytes.Buffer{}); err == nil {
		t.Error("gomount exit 1 must fail the item")
	}
}

// A UAC collection is a scan item when gomount identify confirms it: a zip of
// anything else, an archive identify cannot read and the acquisition-log
// sidecar are not. A collection already scanned is taken without a second
// identify (FORCE identifies afresh), and every gomount child spools on the
// work dir.
func TestScanOverCollections(t *testing.T) {
	in := t.TempDir()
	for _, f := range []string{
		"disk.E01",
		"uac-web01-linux-20260101000000.tar.gz", "uac-web01-linux-20260101000000.log",
		"uac-mac01-macos-20260101000000.zip",
		"done/uac-db01-linux-20250101000000.tar",
		"notes.zip", "broken.tgz",
	} {
		if err := os.MkdirAll(filepath.Join(in, filepath.Dir(f)), 0o755); err != nil {
			t.Fatal(err)
		}
		os.WriteFile(filepath.Join(in, f), []byte("x"), 0o644)
	}
	env := map[string]string{"SIGNATURES_SCAN_INPUT_DIR": in}
	cfg := cfgFor(t, "SIGNATURES_SCAN", env)
	cfg.Tool, cfg.OutDir = "scan", t.TempDir()
	// the already-scanned collection: its record file exists
	doneRec := filepath.Join(cfg.OutDir, "done_uac-db01-linux-20250101000000.tar", "scan.jsonl")
	os.MkdirAll(filepath.Dir(doneRec), 0o755)
	os.WriteFile(doneRec, nil, 0o644)

	calls := filepath.Join(t.TempDir(), "calls")
	gomountBinary = stub(t, "gomount", `printf '%s TMPDIR=%s\n' "$*" "$TMPDIR" >> `+shQuote(calls)+`
case "$1" in
identify)
  case "$2" in
    *uac-*) printf '{"volumes":[{"volume":1,"source":"[root]","fstype":"uac"},{"volume":2,"source":"uac","fstype":"uac-meta"}]}' ;;
    *broken*) echo "gomount: open image: unexpected EOF" >&2; exit 1 ;;
    *) printf '{"volumes":[]}' ;;
  esac ;;
stream) printf 'tar-bytes' ;;
esac`)
	items, err := discoverScan(cfg)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, it := range items {
		rel, _ := filepath.Rel(in, it)
		got = append(got, rel)
	}
	want := []string{"disk.E01", "done/uac-db01-linux-20250101000000.tar",
		"uac-mac01-macos-20260101000000.zip", "uac-web01-linux-20260101000000.tar.gz"}
	if strings.Join(got, " ") != strings.Join(want, " ") {
		t.Fatalf("discover = %v, want %v", got, want)
	}
	raw, _ := os.ReadFile(calls)
	if strings.Contains(string(raw), "uac-db01") {
		t.Errorf("an already-scanned collection was identified again: %s", raw)
	}
	for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		if !strings.HasSuffix(line, "TMPDIR="+cfg.WorkDir) {
			t.Errorf("gomount ran without TMPDIR on the work dir: %q", line)
		}
	}

	// FORCE identifies every candidate afresh
	os.Remove(calls)
	cfg.Force = true
	if _, err := discoverScan(cfg); err != nil {
		t.Fatal(err)
	}
	if raw, _ := os.ReadFile(calls); !strings.Contains(string(raw), "identify "+filepath.Join(in, "done", "uac-db01-linux-20250101000000.tar")) {
		t.Errorf("FORCE did not re-identify the scanned collection: %s", raw)
	}

	// a collection streams like an image: its archive, the default volume, TMPDIR on the work dir
	os.Remove(calls)
	goyaraBinary = stub(t, "goyara", `cat >/dev/null; printf '{"rule":"webshell"}\n'`)
	var out bytes.Buffer
	n, err := processScan(cfg, filepath.Join(in, "uac-web01-linux-20260101000000.tar.gz"), t.TempDir(), &out)
	if err != nil || n != 1 {
		t.Fatalf("process collection = %d, %v", n, err)
	}
	raw, _ = os.ReadFile(calls)
	if want := "stream " + filepath.Join(in, "uac-web01-linux-20260101000000.tar.gz") + " TMPDIR=" + cfg.WorkDir; strings.TrimSpace(string(raw)) != want {
		t.Errorf("gomount call = %q, want %q", strings.TrimSpace(string(raw)), want)
	}
}

func TestPassthroughPath(t *testing.T) {
	hayabusaBinary = stub(t, "hayabusa", "exit 0")
	if p, err := passthroughPath("hayabusa"); err != nil || p != hayabusaBinary {
		t.Errorf("hayabusa resolves to %q, %v; want the baked binary %q", p, err, hayabusaBinary)
	}
	if p, err := passthroughPath("sh"); err != nil || p == "" {
		t.Errorf("sh = %q, %v", p, err)
	}
	if _, err := passthroughPath("no-such-tool-for-this-test"); err == nil {
		t.Error("an absent tool must not resolve")
	}
}

func TestSubtoolBindings(t *testing.T) {
	for name, tool := range subtools {
		if tool.name != "signatures" || tool.subtool != name || tool.prefix != "SIGNATURES_"+strings.ToUpper(name) {
			t.Errorf("%s binding = %+v", name, tool)
		}
	}
}

// zircoliteStub stands in for the Zircolite bundle: it records its argv (one
// line per run, its environment's TMPDIR and cache dir after it) and writes
// one detection row per run into the --timeline it is given, naming the
// --events and --file-pattern it read.
func zircoliteStub(t *testing.T, argvLog string, exit int) string {
	t.Helper()
	return stub(t, "Zircolite", `printf '%s | TMPDIR=%s CACHE=%s\n' "$*" "$TMPDIR" "$ZIRCOLITE_CACHE_DIR" >> `+shQuote(argvLog)+`
ev=""; fp=""; tl=""
while [ $# -gt 0 ]; do case "$1" in --events) ev="$2"; shift;; --file-pattern) fp="$2"; shift;; --timeline) tl="$2"; shift;; esac; shift; done
printf '{"Timestamp":"2026-11-28T03:15:00+00:00","Computer":"web01","Level":"high","RuleTitle":"r","Events":"%s","Pattern":"%s"}\n' "$ev" "$fp" > "$tl"
exit `+strconv.Itoa(exit))
}

func TestZircoliteDiscover(t *testing.T) {
	in := t.TempDir()
	for _, f := range []string{
		"WINHOST/Logs/Security.evtx",
		"web01/var/log/audit/audit.log", "web01/var/log/syslog",
		"centos/var/log/messages-20261128",
		"empty/readme.txt",
		"disk.E01", "disk.E02",
		"uac-db01-linux-20260101000000.tar.gz", "notes.zip",
		"loose.EVTX",
	} {
		os.MkdirAll(filepath.Join(in, filepath.Dir(f)), 0o755)
		os.WriteFile(filepath.Join(in, f), []byte("x"), 0o644)
	}
	env := map[string]string{"SIGNATURES_ZIRCOLITE_INPUT_DIR": in}
	cfg := cfgFor(t, "SIGNATURES_ZIRCOLITE", env)
	cfg.Tool, cfg.OutDir = "zircolite", t.TempDir()
	gomountBinary = stub(t, "gomount", `case "$2" in *uac-*) printf '{"volumes":[{"fstype":"uac"}]}';; *) printf '{"volumes":[]}';; esac`)
	items, err := discoverZircolite(cfg)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, it := range items {
		rel, _ := filepath.Rel(in, it)
		got = append(got, rel)
	}
	want := []string{".", "WINHOST", "centos", "disk.E01", "uac-db01-linux-20260101000000.tar.gz", "web01"}
	if strings.Join(got, " ") != strings.Join(want, " ") {
		t.Fatalf("discover = %v, want %v", got, want)
	}
	env["SIGNATURES_ZIRCOLITE_MIN_LEVEL"] = "severe"
	if _, err := discoverZircolite(cfg); err == nil {
		t.Error("an unknown MIN_LEVEL must be a config error")
	}
}

// A loose Linux root: one run per log family present, read under var/log,
// each with the Linux ruleset and its input flags; every row carries LogType.
func TestZircoliteLinuxHost(t *testing.T) {
	host := t.TempDir()
	for _, f := range []string{"var/log/audit/audit.log", "var/log/audit/audit.log.1", "var/log/syslog", "etc/hostname"} {
		os.MkdirAll(filepath.Join(host, filepath.Dir(f)), 0o755)
		os.WriteFile(filepath.Join(host, f), []byte("x"), 0o644)
	}
	argvLog := filepath.Join(t.TempDir(), "argv")
	zircoliteBinary = zircoliteStub(t, argvLog, 0)
	cfg := cfgFor(t, "SIGNATURES_ZIRCOLITE", map[string]string{})
	var out bytes.Buffer
	n, err := processZircolite(cfg, host, t.TempDir(), &out)
	if err != nil || n != 2 {
		t.Fatalf("process = %d, %v", n, err)
	}
	raw, _ := os.ReadFile(argvLog)
	runs := strings.Split(strings.TrimSpace(string(raw)), "\n")
	if len(runs) != 2 {
		t.Fatalf("runs = %q", runs)
	}
	logs := filepath.Join(host, "var", "log")
	for _, want := range []string{
		"--events " + logs + " --auditd-input --timefield timestamp --file-pattern audit.log* --ruleset " + defaultZircoliteLinuxRules,
		"--events " + logs + " --sysmon-linux-input --file-pattern syslog* --ruleset " + defaultZircoliteLinuxRules,
	} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("no run %q in\n%s", want, raw)
		}
	}
	for _, r := range runs {
		if !strings.Contains(r, "--timeline-scope detections --nolog -q") ||
			!strings.HasSuffix(r, "TMPDIR="+cfg.WorkDir+" CACHE="+filepath.Join(cfg.WorkDir, ".zircolite-cache")) {
			t.Errorf("run without the detections timeline or the work-dir cache: %q", r)
		}
	}
	var types []string
	for _, line := range strings.Split(strings.TrimSpace(out.String()), "\n") {
		var row map[string]any
		if err := json.Unmarshal([]byte(line), &row); err != nil {
			t.Fatal(err)
		}
		types = append(types, row["LogType"].(string))
		if row["RuleTitle"] != "r" {
			t.Errorf("row lost Zircolite's fields: %v", row)
		}
	}
	if strings.Join(types, ",") != "auditd,sysmon_linux" {
		t.Errorf("LogType = %v", types)
	}
	if entries, _ := os.ReadDir(cfg.WorkDir); len(entries) != 0 {
		t.Errorf("timeline files left in the work dir: %v", entries)
	}
}

// A root tree's Linux logs are read under var/log only: an audit.log elsewhere
// in the tree (a backup, an application's own) gets no auditd run, which
// would otherwise fail the item (Zircolite exits 1 when --file-pattern
// matches nothing under --events).
func TestZircoliteLinuxStrayLog(t *testing.T) {
	host := t.TempDir()
	for _, f := range []string{"srv/backup/audit.log", "var/log/syslog"} {
		os.MkdirAll(filepath.Join(host, filepath.Dir(f)), 0o755)
		os.WriteFile(filepath.Join(host, f), []byte("x"), 0o644)
	}
	argvLog := filepath.Join(t.TempDir(), "argv")
	zircoliteBinary = zircoliteStub(t, argvLog, 0)
	cfg := cfgFor(t, "SIGNATURES_ZIRCOLITE", map[string]string{})
	var out bytes.Buffer
	if n, err := processZircolite(cfg, host, t.TempDir(), &out); err != nil || n != 1 {
		t.Fatalf("process = %d, %v", n, err)
	}
	raw, _ := os.ReadFile(argvLog)
	runs := strings.Split(strings.TrimSpace(string(raw)), "\n")
	if len(runs) != 1 || !strings.Contains(runs[0], "--events "+filepath.Join(host, "var", "log")+" --sysmon-linux-input --file-pattern syslog*") {
		t.Errorf("runs = %q, want the one sysmon_linux run over var/log", runs)
	}
}

// A disk image: its event logs and Linux audit/syslog files are pulled into
// scratch (TMPDIR on the work dir), Zircolite runs over that with the Windows
// ruleset for the .evtx, the operator ruleset and MIN_LEVEL apply, and the
// scratch goes.
func TestZircoliteImage(t *testing.T) {
	in := t.TempDir()
	img := filepath.Join(in, "host.vmdk")
	os.WriteFile(img, []byte("KDMV"), 0o644)
	pullLog := filepath.Join(t.TempDir(), "pull")
	gomountBinary = stub(t, "gomount", `printf '%s TMPDIR=%s\n' "$*" "$TMPDIR" > `+shQuote(pullLog)+`
o=""; while [ $# -gt 0 ]; do case "$1" in --out) o="$2"; shift;; esac; shift; done
mkdir -p "$o/Windows/System32/winevt/Logs"; printf 'x' > "$o/Windows/System32/winevt/Logs/Security.evtx"`)
	argvLog := filepath.Join(t.TempDir(), "argv")
	zircoliteBinary = zircoliteStub(t, argvLog, 0)
	cfg := cfgFor(t, "SIGNATURES_ZIRCOLITE", map[string]string{
		"SIGNATURES_ZIRCOLITE_RULES": "/rules/zircolite", "SIGNATURES_ZIRCOLITE_MIN_LEVEL": "High"})
	var out bytes.Buffer
	n, err := processZircolite(cfg, img, t.TempDir(), &out)
	if err != nil || n != 1 {
		t.Fatalf("process image = %d, %v", n, err)
	}
	pull, _ := os.ReadFile(pullLog)
	if want := "materialise --out " + filepath.Join(cfg.WorkDir, "host.vmdk") +
		" --set winevt --select var/log/audit/* --select var/log/syslog* --select var/log/messages* " + img +
		" TMPDIR=" + cfg.WorkDir; strings.TrimSpace(string(pull)) != want {
		t.Errorf("pull = %q\nwant %q", strings.TrimSpace(string(pull)), want)
	}
	raw, _ := os.ReadFile(argvLog)
	if !strings.Contains(string(raw), "--events "+filepath.Join(cfg.WorkDir, "host.vmdk")+" --ruleset /rules/zircolite") ||
		strings.Contains(string(raw), "--file-pattern") || !strings.Contains(string(raw), "--min-level high") {
		t.Errorf("windows run = %s", raw)
	}
	if _, err := os.Stat(filepath.Join(cfg.WorkDir, "host.vmdk")); err == nil {
		t.Error("scratch left behind")
	}
	// nothing on the volume (gomount exit 1): an empty result, not a failure
	gomountBinary = stub(t, "gomount", `exit 1`)
	if n, err := processZircolite(cfg, img, t.TempDir(), &bytes.Buffer{}); err != nil || n != 0 {
		t.Errorf("empty image = %d, %v", n, err)
	}
	// Zircolite failing fails the item
	gomountBinary = stub(t, "gomount", `o=""; while [ $# -gt 0 ]; do case "$1" in --out) o="$2"; shift;; esac; shift; done; mkdir -p "$o"; printf x > "$o/System.evtx"`)
	zircoliteBinary = zircoliteStub(t, argvLog, 1)
	if _, err := processZircolite(cfg, img, t.TempDir(), &bytes.Buffer{}); err == nil || !strings.Contains(err.Error(), "exited 1") {
		t.Errorf("zircolite exit 1 = %v, want a failed item", err)
	}
}

// The zircolite pass-through runs from the temp dir with its cache there
// (the image's / is read-only and Zircolite writes its log into its working
// directory); an operator's ZIRCOLITE_CACHE_DIR is kept, and any other tool
// is left as it is.
func TestPassthroughEnv(t *testing.T) {
	wd, _ := os.Getwd()
	t.Cleanup(func() { os.Chdir(wd) })
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	saved := zircoliteBinary
	t.Cleanup(func() { zircoliteBinary = saved })
	zircoliteBinary = "/opt/dxdfir/zircolite/Zircolite"

	env, err := passthroughEnv("/usr/bin/yara", []string{"A=1"})
	if err != nil || strings.Join(env, " ") != "A=1" {
		t.Fatalf("yara env = %v, %v", env, err)
	}
	if now, _ := os.Getwd(); now != wd {
		t.Errorf("yara pass-through moved the working directory to %s", now)
	}
	env, err = passthroughEnv(zircoliteBinary, []string{"A=1"})
	if err != nil || strings.Join(env, " ") != "A=1 ZIRCOLITE_CACHE_DIR="+filepath.Join(tmp, ".zircolite-cache") {
		t.Fatalf("zircolite env = %v, %v", env, err)
	}
	if now, _ := os.Getwd(); now != tmp {
		t.Errorf("zircolite runs from %s, want %s", now, tmp)
	}
	env, _ = passthroughEnv(zircoliteBinary, []string{"ZIRCOLITE_CACHE_DIR=/work/c"})
	if strings.Join(env, " ") != "ZIRCOLITE_CACHE_DIR=/work/c" {
		t.Errorf("operator cache dir not kept: %v", env)
	}
}

// recordsFixture writes a records.json manifest (what sigma_records.py
// emits) into a rules dir and returns the dir.
func recordsFixture(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	m := `{"source":"SigmaHQ/sigma","revision":"x","targets":[
 {"name":"auditd_exec","platform":"linux","subtools":["goauditd"],"ruleset":"rules_auditd_exec.json","rules":3},
 {"name":"linux_command","platform":"linux","subtools":["gosyslog","goshell"],"ruleset":"rules_linux_command.json","rules":2},
 {"name":"linux_empty","platform":"linux","subtools":["gosyslog"],"ruleset":"rules_linux_empty.json","rules":0},
 {"name":"macos_command","platform":"macos","subtools":["goshell"],"ruleset":"rules_macos_command.json","rules":1}]}`
	os.WriteFile(filepath.Join(dir, "records.json"), []byte(m), 0o644)
	return dir
}

// Records mode: every asset a target's parser wrote records for under the
// flat <sub-tool>/<asset>.jsonl layout is one item, named after the asset; a
// collection's tree below the input, the knowledge store and parsers no
// target reads are not items. A missing manifest, an unknown SOURCE and an
// operator RULES (raw mode's) are config errors.
func TestZircoliteRecordsDiscover(t *testing.T) {
	in := t.TempDir()
	for _, f := range []string{
		"goauditd/web01.jsonl", "gosyslog/web01.jsonl", "goshell/mac01.jsonl", "golaunchd/mac01.jsonl",
		"gowtmp/other01.jsonl",              // no target reads gowtmp
		"case-b/goauditd/db01.jsonl",        // another collection's tree
		"knowledge/web01/disk/gohost.jsonl", // the Layer-1 store
		"goauditd/notes.txt",
	} {
		os.MkdirAll(filepath.Join(in, filepath.Dir(f)), 0o755)
		os.WriteFile(filepath.Join(in, f), []byte("{}\n"), 0o644)
	}
	rules := recordsFixture(t)
	env := map[string]string{"SIGNATURES_ZIRCOLITE_INPUT_DIR": in, "SIGNATURES_ZIRCOLITE_SOURCE": "records",
		"SIGNATURES_ZIRCOLITE_RECORDS_RULES": rules}
	items, err := discoverZircolite(cfgFor(t, "SIGNATURES_ZIRCOLITE", env))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, it := range items {
		names = append(names, batchItemName(in, it))
	}
	if strings.Join(names, ",") != "mac01,web01" {
		t.Errorf("items = %v, want mac01,web01", names)
	}
	for name, bad := range map[string]map[string]string{
		"no manifest":   {"SIGNATURES_ZIRCOLITE_RECORDS_RULES": t.TempDir()},
		"bad source":    {"SIGNATURES_ZIRCOLITE_SOURCE": "both"},
		"rules in mode": {"SIGNATURES_ZIRCOLITE_RULES": "/rules/zircolite/x.json"},
	} {
		e := map[string]string{}
		for k, v := range env {
			e[k] = v
		}
		for k, v := range bad {
			e[k] = v
		}
		if _, err := discoverZircolite(cfgFor(t, "SIGNATURES_ZIRCOLITE", e)); err == nil {
			t.Errorf("%s: want a config error", name)
		}
	}
}

// Records mode runs each target of the asset's platform over each of its
// parsers' records for that asset: --events the parser's folder with
// --file-pattern <asset>.jsonl, JSON lines, EventTime as the time field and
// the target's ruleset; a Mac (golaunchd records) gets the macOS targets
// only, an empty target none; rows carry LogType (the target) and Parser.
func TestZircoliteRecordsProcess(t *testing.T) {
	in := t.TempDir()
	for _, f := range []string{"goauditd/web01.jsonl", "gosyslog/web01.jsonl", "goshell/mac01.jsonl", "golaunchd/mac01.jsonl"} {
		os.MkdirAll(filepath.Join(in, filepath.Dir(f)), 0o755)
		os.WriteFile(filepath.Join(in, f), []byte("{}\n"), 0o644)
	}
	rules := recordsFixture(t)
	argvLog := filepath.Join(t.TempDir(), "argv")
	zircoliteBinary = zircoliteStub(t, argvLog, 0)
	cfg := cfgFor(t, "SIGNATURES_ZIRCOLITE", map[string]string{"SIGNATURES_ZIRCOLITE_INPUT_DIR": in,
		"SIGNATURES_ZIRCOLITE_SOURCE": "records", "SIGNATURES_ZIRCOLITE_RECORDS_RULES": rules,
		"SIGNATURES_ZIRCOLITE_MIN_LEVEL": "medium"})
	var out bytes.Buffer
	n, err := processZircolite(cfg, filepath.Join(in, "web01"), t.TempDir(), &out)
	if err != nil || n != 2 {
		t.Fatalf("web01 = %d, %v", n, err)
	}
	raw, _ := os.ReadFile(argvLog)
	runs := strings.Split(strings.TrimSpace(string(raw)), "\n")
	want := []string{
		"--events " + filepath.Join(in, "goauditd") + " --jsonl --file-pattern web01.jsonl --timefield EventTime --ruleset " + filepath.Join(rules, "rules_auditd_exec.json"),
		"--events " + filepath.Join(in, "gosyslog") + " --jsonl --file-pattern web01.jsonl --timefield EventTime --ruleset " + filepath.Join(rules, "rules_linux_command.json"),
	}
	if len(runs) != len(want) {
		t.Fatalf("runs = %q", runs)
	}
	for i, w := range want {
		if !strings.HasPrefix(runs[i], w) || !strings.Contains(runs[i], "--timeline-scope detections --nolog -q --min-level medium") {
			t.Errorf("run %d = %q, want it to start %q", i, runs[i], w)
		}
	}
	var got []string
	for _, line := range strings.Split(strings.TrimSpace(out.String()), "\n") {
		var row map[string]any
		json.Unmarshal([]byte(line), &row)
		got = append(got, fmt.Sprint(row["LogType"], "/", row["Parser"]))
	}
	if strings.Join(got, ",") != "auditd_exec/goauditd,linux_command/gosyslog" {
		t.Errorf("rows = %v", got)
	}
	// the Mac: macOS targets only, over its shell history
	os.Remove(argvLog)
	out.Reset()
	if n, err := processZircolite(cfg, filepath.Join(in, "mac01"), t.TempDir(), &out); err != nil || n != 1 {
		t.Fatalf("mac01 = %d, %v", n, err)
	}
	raw, _ = os.ReadFile(argvLog)
	if !strings.Contains(string(raw), "rules_macos_command.json") || strings.Count(strings.TrimSpace(string(raw)), "\n") != 0 {
		t.Errorf("mac01 runs = %s", raw)
	}
}
