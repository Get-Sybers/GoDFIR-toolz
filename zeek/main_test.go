package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Get-Sybers/gopinfo/framework"
)

// fakeZeek writes a stand-in zeek script that records its argv and drops two
// small logs into the current directory, the way zeek does.
func fakeZeek(t *testing.T) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "zeek")
	script := "#!/bin/sh\n" +
		"printf '%s\\n' \"$@\" > argv.txt\n" +
		"printf '#separator \\\\x09\\n#fields\\tts\\tuid\\nrow1\\nrow2\\n#close\\n' > conn.log\n" +
		"printf '#fields\\tts\\nrow1\\n' > dns.log\n"
	if err := os.WriteFile(p, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestIsCaptureByExtensionAndMagic(t *testing.T) {
	dir := t.TempDir()
	byName := filepath.Join(dir, "trace.PCAP")
	os.WriteFile(byName, []byte("not really"), 0o644)
	byMagic := filepath.Join(dir, "capture.bin")
	os.WriteFile(byMagic, append([]byte{0xd4, 0xc3, 0xb2, 0xa1}, make([]byte, 20)...), 0o644)
	pcapng := filepath.Join(dir, "capture.dat")
	os.WriteFile(pcapng, append([]byte{0x0a, 0x0d, 0x0d, 0x0a}, make([]byte, 20)...), 0o644)
	other := filepath.Join(dir, "notes.txt")
	os.WriteFile(other, []byte("hello world"), 0o644)
	for p, want := range map[string]bool{byName: true, byMagic: true, pcapng: true, other: false} {
		if got := isCapture(p); got != want {
			t.Errorf("isCapture(%s) = %v, want %v", filepath.Base(p), got, want)
		}
	}
}

func TestZeekArgs(t *testing.T) {
	cfg := &framework.Config{Format: "json", Getenv: func(k string) string {
		if k == "ZEEK_SCRIPTS" {
			return "local Log::default_rotation_interval=0sec"
		}
		return ""
	}, Prefix: "ZEEK"}
	got := strings.Join(zeekArgs(cfg, "/input/x.pcap"), " ")
	want := "-C -r /input/x.pcap LogAscii::use_json=T LogAscii::json_timestamps=JSON::TS_ISO8601 local Log::default_rotation_interval=0sec"
	if got != want {
		t.Errorf("json args = %q", got)
	}
	cfg.Format = "tsv"
	if got := strings.Join(zeekArgs(cfg, "/input/x.pcap"), " "); got != "-C -r /input/x.pcap local Log::default_rotation_interval=0sec" {
		t.Errorf("tsv args = %q", got)
	}
}

func TestProcessJSONRenamesAndIndexes(t *testing.T) {
	zeekBinary = fakeZeek(t)
	itemDir := t.TempDir()
	cfg := &framework.Config{Tool: "zeek", Prefix: "ZEEK", Format: "json", Getenv: func(string) string { return "" }}
	var idx bytes.Buffer
	n, err := process(cfg, "/input/one.pcap", itemDir, &idx)
	if err != nil {
		t.Fatal(err)
	}
	if n != 3 {
		t.Errorf("records = %d, want 3 (2 conn + 1 dns)", n)
	}
	for _, name := range []string{"conn.json", "dns.json"} {
		if _, err := os.Stat(filepath.Join(itemDir, name)); err != nil {
			t.Errorf("%s missing after rename: %v", name, err)
		}
	}
	if left, _ := filepath.Glob(filepath.Join(itemDir, "*.log")); len(left) != 0 {
		t.Errorf("*.log left behind in json mode: %v", left)
	}
	var lines []logIndexEntry
	for _, l := range strings.Split(strings.TrimSpace(idx.String()), "\n") {
		var e logIndexEntry
		if err := json.Unmarshal([]byte(l), &e); err != nil {
			t.Fatalf("index line %q: %v", l, err)
		}
		lines = append(lines, e)
	}
	if len(lines) != 2 || lines[0].Log != "conn.json" || lines[0].Records != 2 {
		t.Errorf("index = %+v", lines)
	}
	argv, _ := os.ReadFile(filepath.Join(itemDir, "argv.txt"))
	if !strings.Contains(string(argv), "LogAscii::use_json=T") {
		t.Errorf("zeek argv lacks the JSON option: %q", argv)
	}
}

func TestProcessTSVKeepsLogs(t *testing.T) {
	zeekBinary = fakeZeek(t)
	itemDir := t.TempDir()
	cfg := &framework.Config{Tool: "zeek", Prefix: "ZEEK", Format: "tsv", Getenv: func(string) string { return "" }}
	if _, err := process(cfg, "/input/one.pcap", itemDir, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(itemDir, "conn.log")); err != nil {
		t.Errorf("conn.log missing in tsv mode: %v", err)
	}
}

func TestProcessZeekFailure(t *testing.T) {
	p := filepath.Join(t.TempDir(), "zeek")
	os.WriteFile(p, []byte("#!/bin/sh\nexit 3\n"), 0o755)
	zeekBinary = p
	cfg := &framework.Config{Tool: "zeek", Prefix: "ZEEK", Format: "json", Getenv: func(string) string { return "" }}
	if _, err := process(cfg, "/input/bad.pcap", t.TempDir(), &bytes.Buffer{}); err == nil {
		t.Error("a failing zeek must fail the item")
	}
}

// TestEveryCaptureIsRead runs the whole batch over captures whose names meet once
// they are folder names. Each has to get a folder of its own: in a shared one the
// second would count as done, and nobody would look at its traffic.
func TestEveryCaptureIsRead(t *testing.T) {
	zeekBinary = fakeZeek(t)
	in, out := t.TempDir(), t.TempDir()
	names := []string{"a b.pcap", "a_b.pcap", "a_b.pcapng", "alone.pcap", ".pcap"}
	for _, name := range names {
		if err := os.WriteFile(filepath.Join(in, name), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	env := map[string]string{"ZEEK_INPUT_DIR": in, "ZEEK_OUT_DIR": out, "ZEEK_WORK_DIR": t.TempDir()}
	var buf bytes.Buffer
	code := framework.Run(zeekTool, framework.Options{Version: "test"}, func(k string) string { return env[k] }, &buf)
	var sum framework.Summary
	if err := json.Unmarshal(buf.Bytes(), &sum); err != nil || code != 0 {
		t.Fatalf("code %d, %v: %s", code, err, buf.String())
	}
	if sum.Processed != len(names) || sum.Skipped != 0 {
		t.Errorf("processed %d and skipped %d of %d captures: %s", sum.Processed, sum.Skipped, len(names), buf.String())
	}
	read := map[string]bool{}
	for _, dir := range sum.Outputs {
		argv, err := os.ReadFile(filepath.Join(dir, "argv.txt"))
		if err != nil || filepath.Dir(dir) != out {
			t.Errorf("%s is no folder of its own below the output root: %v", dir, err)
		}
		for _, name := range names {
			if strings.Contains(string(argv), "-r\n"+filepath.Join(in, name)+"\n") {
				read[name] = true
			}
		}
	}
	if len(read) != len(names) {
		t.Errorf("zeek was given %v", read)
	}
	if _, err := os.Stat(filepath.Join(out, "alone", "zeek.jsonl")); err != nil {
		t.Errorf("a capture whose name is its own keeps its folder: %v", err)
	}
}

func TestContractEmbedded(t *testing.T) {
	if !strings.Contains(contractYML, "zeek") {
		t.Error("contract.yml is not embedded")
	}
}
