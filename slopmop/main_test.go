package main

import (
	"archive/tar"
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Get-Sybers/gopinfo/framework"
)

// fakeSlopmop writes a stand-in that records its argv, saves the files the
// records are made of the way slopmop does, and then runs `end`.
func fakeSlopmop(t *testing.T, end string) (argv string) {
	t.Helper()
	dir := t.TempDir()
	argv = filepath.Join(dir, "argv")
	p := filepath.Join(dir, "slopmop")
	script := `#!/bin/sh
printf '%s\n' "$*" >> ` + argv + `
printf 'TMPDIR=%s\n' "$TMPDIR" >> ` + argv + `
while [ $# -gt 0 ]; do case "$1" in
  -outdir) out=$2; shift ;;
  -start) [ "$2" = yesterday ] && { echo 'error: -start takes a day, not "yesterday"' >&2; exit 2; }; shift ;;
esac; shift; done
save() {
  mkdir -p "$out"
  for f in report.txt report.md report.html findings.csv; do echo x > "$out/$f"; done
  cat > "$out/report.json" <<'J'
[{"item":"files","section":"summary","value":2,"detail":null},
 {"item":"203.0.113.9","section":"targeted","value":"medium"},
 {"item":"root","section":"exposure","value":"low"},
 {"item":"Persistence established","section":"impact","value":"high"}]
J
  echo '[{"finding":"AccountCreation","severity":"high","indicator":null,"evidence":[{"file":"a.sh","line":2}]}]' > "$out/findings.json"
  echo '[]' > "$out/targeted.json"
  echo '[{"step":1,"name":"a.sh","tactics":"Persistence"},{"step":1,"name":"b.txt","tactics":null}]' > "$out/trace.json"
  printf 'name,path,size,note\na.sh,/a.sh,12,\nb.txt,/b.txt,3,\n' > "$out/files.csv"
  printf 'from,intent,seconds\n' > "$out/intents.csv"
  printf 'kind,value,count\n' > "$out/exposure.csv"
  echo db > "$out/knowledge.db"
}
` + end + "\n"
	if err := os.WriteFile(p, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	was := slopmopBinary
	slopmopBinary = p
	t.Cleanup(func() { slopmopBinary = was })
	return argv
}

func write(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

// writeAt is write, with the file last modified at that hour of 22 October 2026.
func writeAt(t *testing.T, path string, data []byte, hour int) {
	t.Helper()
	write(t, path, data)
	at := time.Date(2026, 10, 22, hour, 0, 0, 0, time.UTC)
	if err := os.Chtimes(path, at, at); err != nil {
		t.Fatal(err)
	}
}

// tarOf is a tar whose members have the given names.
func tarOf(t *testing.T, names ...string) []byte {
	t.Helper()
	var b bytes.Buffer
	w := tar.NewWriter(&b)
	for _, n := range names {
		if err := w.WriteHeader(&tar.Header{Name: n, Mode: 0o644, Size: 1}); err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte("x")); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// batchRun runs the entrypoint over in and returns its exit code and summary.
func batchRun(t *testing.T, in, out string, env map[string]string) (int, summary) {
	t.Helper()
	work := t.TempDir()
	var line bytes.Buffer
	code := run(func(k string) string {
		switch k {
		case "SLOPMOP_INPUT_DIR":
			return in
		case "SLOPMOP_OUT_DIR":
			return out
		case "SLOPMOP_WORK_DIR":
			return work
		}
		return env[k]
	}, &line)
	if strings.Count(line.String(), "\n") != 1 {
		t.Fatalf("stdout must be one line, got %q", line.String())
	}
	var s summary
	if err := json.Unmarshal(line.Bytes(), &s); err != nil {
		t.Fatal(err)
	}
	if s.Exit != code {
		t.Errorf("summary exit %d, process exit %d", s.Exit, code)
	}
	return code, s
}

func readLines(t *testing.T, path string) []string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimSpace(string(b)), "\n")
}

func TestDiscoverTakesImagesAndCollections(t *testing.T) {
	in := t.TempDir()
	for _, name := range []string{"host7.E01", "host7.E02", "vm/web.vmdk", "vm/web-flat.vmdk", "vm/web.vmx", "notes.txt"} {
		write(t, filepath.Join(in, name), []byte("x"))
	}
	write(t, filepath.Join(in, "uac-web01-linux-20260101000000.tar"), tarOf(t, "uac.log", "[root]/etc/passwd"))
	write(t, filepath.Join(in, "a collection under any name"), tarOf(t, "[root]/etc/passwd"))
	write(t, filepath.Join(in, "backup.tar"), tarOf(t, "etc/passwd"))
	got, err := discover(&framework.Config{InputDir: in, WorkDir: t.TempDir(), Prefix: "SLOPMOP", Getenv: func(string) string { return "" }})
	if err != nil {
		t.Fatal(err)
	}
	for i := range got {
		got[i], _ = filepath.Rel(in, got[i])
	}
	want := []string{"a collection under any name", "host7.E01", "uac-web01-linux-20260101000000.tar", "vm/web.vmdk"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("items = %q, want %q", got, want)
	}
}

func TestBatchReadsEachItemInPlace(t *testing.T) {
	argv := fakeSlopmop(t, "save")
	in, out := t.TempDir(), t.TempDir()
	writeAt(t, filepath.Join(in, "host7.E01"), []byte("x"), 9)
	write(t, filepath.Join(in, "uac.tar"), tarOf(t, "uac.log", "[root]/etc/passwd"))
	code, s := batchRun(t, in, out, map[string]string{"SLOPMOP_LOG_LEVEL": "error"})
	if code != 0 || s.Status != "ok" || s.Processed != 2 || s.Incomplete != nil {
		t.Fatalf("code %d, summary %+v", code, s)
	}
	ran := readLines(t, argv)
	for i, want := range []string{
		"-m " + in + "/host7.E01 -inputdir / -outdir " + out + "/host7 -progress hidden report summary",
		"-m " + in + "/uac.tar -inputdir [root]:/ -outdir " + out + "/uac -progress hidden report summary",
	} {
		if ran[i*2] != want {
			t.Errorf("run %d:\n got %s\nwant %s", i, ran[i*2], want)
		}
		if tmp := strings.TrimPrefix(ran[i*2+1], "TMPDIR="); tmp == "" || tmp == os.TempDir() {
			t.Errorf("run %d unpacks into %q, not the work dir", i, tmp)
		}
	}
	got := readLines(t, filepath.Join(out, "host7", "slopmop.jsonl"))
	want := []string{
		`{"class":"run","run":{"version":"0.0.0-dev","item":"host7.E01","size":1,"modified":"2026-10-22T09:00:00Z","folder":"/"}}`,
		`{"class":"report","report":{"item":"files","section":"summary","value":2}}`,
		`{"class":"report","report":{"item":"Persistence established","section":"impact","value":"high"}}`,
		`{"class":"finding","finding":{"finding":"AccountCreation","severity":"high","evidence":[{"file":"a.sh","line":2}]}}`,
		`{"class":"trace","trace":{"step":1,"name":"a.sh","tactics":"Persistence"}}`,
		`{"class":"file","file":{"name":"a.sh","path":"/a.sh","size":12}}`,
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("records:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	for _, name := range savedFiles {
		st, err := os.Stat(filepath.Join(out, "host7", name))
		if err != nil || st.Mode().Perm() != 0o644 {
			t.Errorf("%s: %v, %v", name, st, err)
		}
	}
	if code, s = batchRun(t, in, out, nil); code != 0 || s.Skipped != 2 || s.Processed != 0 {
		t.Errorf("rerun: code %d, summary %+v", code, s)
	}
}

func TestOptionsReachSlopmop(t *testing.T) {
	argv := fakeSlopmop(t, "save")
	in, out := t.TempDir(), t.TempDir()
	write(t, filepath.Join(in, "uac.tar"), tarOf(t, "uac.log"))
	code, _ := batchRun(t, in, out, map[string]string{
		"SLOPMOP_FOLDER": "uac:/live_response", "SLOPMOP_START": "2026-10-22", "SLOPMOP_CORES": "50", "SLOPMOP_LOG_LEVEL": "error",
	})
	if code != 0 {
		t.Fatalf("code %d", code)
	}
	ran := readLines(t, argv)
	last := ran[len(ran)-2]
	for _, want := range []string{"-inputdir uac:/live_response ", "-start 2026-10-22 -cores 50 report summary"} {
		if !strings.Contains(last, want) {
			t.Errorf("argv %q lacks %q", last, want)
		}
	}
	first := readLines(t, filepath.Join(out, "uac", "slopmop.jsonl"))[0]
	if want := `"folder":"uac:/live_response","start":"2026-10-22"}}`; !strings.HasSuffix(first, want) {
		t.Errorf("run record %s, want it to end in %s", first, want)
	}
}

func TestWrongOptionIsAConfigError(t *testing.T) {
	fakeSlopmop(t, "save")
	in := t.TempDir()
	write(t, filepath.Join(in, "host7.E01"), []byte("x"))
	code, s := batchRun(t, in, t.TempDir(), map[string]string{"SLOPMOP_START": "yesterday"})
	if code != 2 || s.Status != "config_error" || !strings.Contains(s.Error, "-start takes a day") {
		t.Errorf("code %d, summary %+v", code, s)
	}
}

func TestAnImageReadInPartIsKept(t *testing.T) {
	fakeSlopmop(t, "save; echo 'error: volume p2 was not read' >&2; exit 1")
	in, out := t.TempDir(), t.TempDir()
	write(t, filepath.Join(in, "host7.E01"), []byte("x"))
	code, s := batchRun(t, in, out, nil)
	if code != 3 || s.Status != "partial" || s.Processed != 1 || s.Failed != 0 {
		t.Fatalf("code %d, summary %+v", code, s)
	}
	if len(s.Incomplete) != 1 || s.Incomplete[0].Error != "volume p2 was not read" {
		t.Errorf("incomplete = %+v", s.Incomplete)
	}
	first := readLines(t, filepath.Join(out, "host7", "slopmop.jsonl"))[0]
	if !strings.Contains(first, `"incomplete":"volume p2 was not read"`) {
		t.Errorf("run record %s", first)
	}
}

func TestAnImageNotReadFails(t *testing.T) {
	fakeSlopmop(t, "echo 'error: not an image' >&2; exit 1")
	in, out := t.TempDir(), t.TempDir()
	write(t, filepath.Join(in, "host7.E01"), []byte("x"))
	// what an earlier run saved is not taken for this one's
	write(t, filepath.Join(out, "host7", storeFile), []byte("old"))
	code, s := batchRun(t, in, out, nil)
	if code != 1 || s.Failed != 1 || s.Failures[0] != (framework.Failure{Item: filepath.Join(in, "host7.E01"), Error: "slopmop: not an image"}) {
		t.Fatalf("code %d, summary %+v", code, s)
	}
	if _, err := os.Stat(filepath.Join(out, "host7", "slopmop.jsonl")); err == nil {
		t.Error("a failed item left a record file")
	}
}

func TestCellValueUndoesTheSpreadsheetForm(t *testing.T) {
	for _, c := range []struct{ key, cell, want string }{
		{"size", "12", `12`},
		{"value", "12", `"12"`},
		{"value", "'-p@ss", `"-p@ss"`},
		{"value", "'quoted'", `"'quoted'"`},
		{"value", `"a\tb "`, `"a\tb "`},
		{"value", `"not go`, `"\"not go"`},
		{"value", "a<b&c", `"a<b&c"`},
	} {
		got, err := cellValue(c.key, c.cell)
		if err != nil || string(got) != c.want {
			t.Errorf("cellValue(%s, %s) = %s, %v; want %s", c.key, c.cell, got, err, c.want)
		}
	}
}

func TestALongTextIsCutAndNamed(t *testing.T) {
	long, err := json.Marshal(strings.Repeat("é", maxText))
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	for name, text := range map[string]string{
		"report.json": "[]", "targeted.json": "[]", "trace.json": "[]",
		"findings.json": `[{"finding":"x","files":` + string(long) + `}]`,
		"intents.csv":   "intent\n", "exposure.csv": "kind\n", "files.csv": "name\n",
	} {
		write(t, filepath.Join(dir, name), []byte(text))
	}
	var out bytes.Buffer
	n, err := writeRecords(&out, dir, scope{Version: "1", Folder: "/"})
	if err != nil || n != 2 {
		t.Fatalf("%d records, %v", n, err)
	}
	var rec struct {
		Finding struct{ Files string }
		Cut     []string
	}
	if err := json.Unmarshal(bytes.Split(out.Bytes(), []byte("\n"))[1], &rec); err != nil {
		t.Fatal(err)
	}
	if len(rec.Finding.Files) != maxText || !reflect.DeepEqual(rec.Cut, []string{"files"}) {
		t.Errorf("%d bytes, cut %v", len(rec.Finding.Files), rec.Cut)
	}
}
