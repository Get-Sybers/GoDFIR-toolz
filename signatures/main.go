// signatures-entry — the multi-tool dispatcher ENTRYPOINT of
// get-sybers/signatures (docs/framework 04 §4.3).
//
//	signatures-entry yara | suricata | hayabusa | scan
//	    Self-orchestrate that sub-tool from its own env block
//	    (SIGNATURES_YARA_*, SIGNATURES_SURICATA_*, SIGNATURES_HAYABUSA_*,
//	    SIGNATURES_SCAN_*): discover the inputs under its INPUT_DIR, batch over
//	    them into one output folder per item under its OUT_DIR, skip items that
//	    already have valid output unless FORCE is set, print exactly one JSON
//	    summary line on stdout and exit 0 / 1 / 2 / 3 (batch.go).
//
//	signatures-entry <tool> <args...>
//	    The debug pass-through: exec one of the image's own tools (yara,
//	    suricata, hayabusa, gomount, goyara, the scan-list.sh loop, sh) with
//	    that argv verbatim.
//
//	signatures-entry --version | --print-contract
//
// The sub-tools:
//
//	yara      one item per immediate child of INPUT_DIR (a staged tree or a
//	          file); `yara -w -s -N -r <rules> <item>`; one record per rule hit
//	suricata  one item per capture (pcap/pcapng); `suricata -r <capture> -l
//	          <item dir> -k none -S <rules> [--set …]`; records = eve.json lines
//	hayabusa  one item per directory under INPUT_DIR that holds .evtx files,
//	          and one per disk image directly under it — the baked gomount pulls
//	          its event logs (the winevt set) into WORK_DIR, hayabusa runs over
//	          that, the scratch goes; `hayabusa dfir-timeline --directory <item>
//	          --output … --output-type jsonl`; records = detections
//	zircolite one item per host: every immediate subdirectory holding a log
//	          Zircolite reads (Windows .evtx; Linux auditd audit.log*, Sysmon
//	          for Linux in syslog*/messages*), every disk image and every UAC
//	          collection directly under INPUT_DIR (gomount pulls those logs into
//	          WORK_DIR); Zircolite runs each log family present with its Sigma
//	          ruleset (Windows or Linux); records = detections
//	scan      one item per disk image, and per UAC collection (the tar.gz/tar/zip
//	          the Unix-like Artifacts Collector writes) that `gomount identify`
//	          confirms by content; `gomount stream <item> | goyara --rules
//	          <rules>`; records = rule hits across the image's (the collection
//	          host's) files
package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"syscall"
)

// The executables the dispatcher drives; tests point them at stand-ins.
var (
	yaraBinary     = "yara"
	suricataBinary = "suricata"
	hayabusaBinary = "/opt/dxdfir/hayabusa/hayabusa"
	hayabusaHome   = "/opt/dxdfir/hayabusa"
	gomountBinary  = "gomount"
	goyaraBinary   = "goyara"
	// the baked Zircolite release: a self-contained bundle (its own Python
	// runtime, dependencies and rulesets) under /opt/dxdfir/zircolite
	zircoliteHome   = "/opt/dxdfir/zircolite"
	zircoliteBinary = "/opt/dxdfir/zircolite/Zircolite"
	// records mode's rules: SigmaHQ converted onto the Go parsers' records at
	// build time (sigma_records.py), with the records.json manifest
	zircoliteRecordsRules = "/opt/dxdfir/zircolite/records"
)

const (
	defaultYaraRules     = "/opt/dxdfir/yara-rules/detectraptor/detectraptor.yar"
	defaultSuricataRules = "/opt/dxdfir/suricata-rules/suricata.rules"
	defaultHayabusaRules = "/opt/dxdfir/hayabusa/rules"
	// Zircolite's own rulesets, Sigma rules already converted to SQL: the
	// Windows one covers Sysmon and the generic channels (Zircolite's default),
	// the Linux one auditd and Sysmon for Linux
	defaultZircoliteWindowsRules = "/opt/dxdfir/zircolite/rules/rules_windows_merged.json"
	defaultZircoliteLinuxRules   = "/opt/dxdfir/zircolite/rules/rules_linux.json"
)

// passthrough is the allow-list of argv[0] values the pass-through mode execs.
var passthrough = map[string]bool{
	"yara": true, "suricata": true, "hayabusa": true, hayabusaBinary: true,
	"gomount": true, "goyara": true, "/opt/dxdfir/scan-list.sh": true, "sh": true, "/bin/sh": true,
	"zircolite": true, zircoliteBinary: true,
}

// subtools maps a sub-tool name to its batch binding.
var subtools = map[string]batchTool{
	"yara": {name: "signatures", subtool: "yara", prefix: "SIGNATURES_YARA", formats: []string{"json"}, discover: discoverYara, process: processYara},
	"suricata": {name: "signatures", subtool: "suricata", prefix: "SIGNATURES_SURICATA", formats: []string{"json"}, discover: discoverSuricata, process: processSuricata,
		dropExts: map[string]bool{".pcap": true, ".pcapng": true, ".cap": true}},
	"hayabusa": {name: "signatures", subtool: "hayabusa", prefix: "SIGNATURES_HAYABUSA", formats: []string{"json"}, discover: discoverHayabusa, process: processHayabusa},
	"scan":     {name: "signatures", subtool: "scan", prefix: "SIGNATURES_SCAN", formats: []string{"json"}, discover: discoverScan, process: processScan},
	"zircolite": {name: "signatures", subtool: "zircolite", prefix: "SIGNATURES_ZIRCOLITE", formats: []string{"json"},
		discover: discoverZircolite, process: processZircolite},
}

// ---- shared helpers ------------------------------------------------------------

// walkFiles returns every regular file under root, sorted; unreadable subtrees
// are noted and skipped, an unreadable root is an error.
func walkFiles(cfg *batchConfig, root string) ([]string, error) {
	var out []string
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if p == root {
				return err
			}
			cfg.logf(logWarn, "skipping unreadable %s: %v", p, err)
			if d != nil && d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if !d.IsDir() {
			out = append(out, p)
		}
		return nil
	})
	sort.Strings(out)
	return out, err
}

// children returns the immediate entries of dir, sorted.
func children(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(entries))
	for _, e := range entries {
		out = append(out, filepath.Join(dir, e.Name()))
	}
	sort.Strings(out)
	return out, nil
}

// runTool runs one external command with its stdout and stderr sent to the
// container's stderr, returning the exit code and any launch error.
func runTool(cfg *batchConfig, dir string, name string, args ...string) (int, error) {
	cfg.logf(logDebug, "exec %s %s", name, strings.Join(args, " "))
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	cmd.Stdout = os.Stderr
	cmd.Stderr = os.Stderr
	err := cmd.Run()
	if exitErr, ok := err.(*exec.ExitError); ok {
		return exitErr.ExitCode(), nil
	}
	return 0, err
}

// countLines counts the non-empty lines of a file (0 when it is absent).
func countLines(path string) int {
	f, err := os.Open(path)
	if err != nil {
		return 0
	}
	defer f.Close()
	n := 0
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1024*1024), 64*1024*1024)
	for sc.Scan() {
		if strings.TrimSpace(sc.Text()) != "" {
			n++
		}
	}
	return n
}

var captureExts = map[string]bool{".pcap": true, ".pcapng": true, ".cap": true}

// imageExts is the disk-image item allowlist by extension: every container
// gomount decodes — EWF, raw/dd/img/001/bin, AFF4, VMware, Hyper-V, QEMU
// and VirtualBox disks, and Apple's DMG and sparseimage.
var imageExts = map[string]bool{".e01": true, ".ex01": true, ".raw": true, ".dd": true, ".img": true, ".vmdk": true, ".vhd": true, ".vhdx": true, ".qcow2": true, ".qcow": true, ".vdi": true, ".dmg": true, ".sparseimage": true, ".aff4": true, ".001": true, ".bin": true}

// imagePart matches the parts of ANOTHER image item — a VMDK's flat or split
// (-sNNN) extents, an EWF set's continuation segments — never items themselves.
var imagePart = regexp.MustCompile(`(?i)(-flat\.vmdk|-s[0-9]{3,}\.vmdk|\.e(0[2-9]|[1-9][0-9]|[a-z]{2}))$`)

func hasExt(p string, set map[string]bool) bool { return set[strings.ToLower(filepath.Ext(p))] }

// isImageItem reports whether p names a disk image that is an item.
func isImageItem(p string) bool { return hasExt(p, imageExts) && !imagePart.MatchString(p) }

// ---- yara ------------------------------------------------------------------------

// yaraMatch is one rule hit, in the record shape goyara emits.
type yaraMatch struct {
	Tool    string       `json:"tool"`
	Rule    string       `json:"rule"`
	Tags    []string     `json:"tags"`
	Target  string       `json:"target"`
	Strings []yaraString `json:"strings"`
}

type yaraString struct {
	Offset string `json:"offset"`
	Name   string `json:"name"`
	Data   string `json:"data"`
}

// discoverYara: every immediate child of the input root is one scan target.
func discoverYara(cfg *batchConfig) ([]string, error) { return children(cfg.InputDir) }

// parseYaraOutput turns `yara -s` text into match records: a hit line is
// `<rule> [tag,…] <target>` (tags optional), followed by `0x<offset>:$<name>:
// <data>` string lines.
func parseYaraOutput(r io.Reader, base string) []yaraMatch {
	var out []yaraMatch
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 1024*1024), 64*1024*1024)
	for sc.Scan() {
		line := sc.Text()
		if strings.HasPrefix(line, "0x") && len(out) > 0 {
			parts := strings.SplitN(line, ":", 3)
			if len(parts) == 3 {
				out[len(out)-1].Strings = append(out[len(out)-1].Strings,
					yaraString{Offset: parts[0], Name: parts[1], Data: strings.TrimPrefix(parts[2], " ")})
			}
			continue
		}
		rule, rest, ok := strings.Cut(line, " ")
		if !ok || rule == "" {
			continue
		}
		var tags []string
		if strings.HasPrefix(rest, "[") {
			if end := strings.Index(rest, "]"); end > 0 {
				if end > 1 {
					tags = strings.Split(rest[1:end], ",")
				}
				rest = strings.TrimSpace(rest[end+1:])
			}
		}
		target := rest
		if base != "" {
			if rel, err := filepath.Rel(base, rest); err == nil && !strings.HasPrefix(rel, "..") {
				target = rel
			}
		}
		if tags == nil {
			tags = []string{}
		}
		out = append(out, yaraMatch{Tool: "yara", Rule: rule, Tags: tags, Target: target, Strings: []yaraString{}})
	}
	return out
}

// processYara scans one item recursively with the rules and writes one record
// per hit. yara's exit 0 covers match and no-match alike; anything else is a
// scan failure.
func processYara(cfg *batchConfig, item, _ string, w io.Writer) (int, error) {
	args := []string{"-w", "-s", "-N", "-r"}
	args = append(args, strings.Fields(cfg.env("ARGS", ""))...)
	args = append(args, cfg.env("RULES", defaultYaraRules), item)
	cfg.logf(logDebug, "exec %s %s", yaraBinary, strings.Join(args, " "))
	cmd := exec.Command(yaraBinary, args...)
	cmd.Stderr = os.Stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return 0, err
	}
	if err := cmd.Start(); err != nil {
		return 0, err
	}
	matches := parseYaraOutput(stdout, cfg.InputDir)
	if err := cmd.Wait(); err != nil {
		return 0, fmt.Errorf("yara: %w", err)
	}
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	for _, m := range matches {
		if err := enc.Encode(m); err != nil {
			return 0, err
		}
	}
	return len(matches), nil
}

// ---- suricata ----------------------------------------------------------------------

func discoverSuricata(cfg *batchConfig) ([]string, error) {
	files, err := walkFiles(cfg, cfg.InputDir)
	if err != nil {
		return nil, err
	}
	var items []string
	for _, p := range files {
		if hasExt(p, captureExts) {
			items = append(items, p)
		}
	}
	return items, nil
}

// suricataIndex is the item index line: where the EVE output landed.
type suricataIndex struct {
	Eve     string `json:"eve"`
	Records int    `json:"records"`
}

// processSuricata replays one capture offline into itemDir (eve.json and
// suricata's own logs land there) and indexes the EVE record count.
func processSuricata(cfg *batchConfig, item, itemDir string, w io.Writer) (int, error) {
	eve := filepath.Join(itemDir, "eve.json")
	os.Remove(eve)
	args := []string{"-r", item, "-l", itemDir, "-k", "none",
		"-S", cfg.env("RULES", defaultSuricataRules),
		"--pidfile", filepath.Join(cfg.WorkDir, "suricata.pid"),
		"--set", "unix-command.enabled=no"}
	for _, kv := range strings.Fields(strings.ReplaceAll(cfg.env("SET", ""), ",", " ")) {
		args = append(args, "--set", kv)
	}
	args = append(args, strings.Fields(cfg.env("ARGS", ""))...)
	code, err := runTool(cfg, itemDir, suricataBinary, args...)
	if err != nil {
		return 0, fmt.Errorf("suricata: %w", err)
	}
	if code != 0 {
		return 0, fmt.Errorf("suricata exited %d", code)
	}
	if _, err := os.Stat(eve); err != nil {
		return 0, fmt.Errorf("suricata produced no eve.json")
	}
	n := countLines(eve)
	return n, json.NewEncoder(w).Encode(suricataIndex{Eve: "eve.json", Records: n})
}

// ---- staging an image's logs ---------------------------------------------------------

// stageImage pulls what the selectors name (gomount materialise --set/--select)
// out of one disk image or UAC collection into a scratch tree under the work
// dir, and returns it with the cleanup that removes it. gomount's exit 1
// (nothing on the volume matched) is an empty tree, not an error. The pull
// runs with TMPDIR on the work dir: a gzip'd collection is spooled there.
func stageImage(cfg *batchConfig, item string, selectors ...string) (string, func(), error) {
	scratch := filepath.Join(cfg.WorkDir, filepath.Base(item))
	if err := os.RemoveAll(scratch); err != nil {
		return "", nil, fmt.Errorf("clear scratch %s: %w", scratch, err)
	}
	if err := os.MkdirAll(scratch, 0o755); err != nil {
		return "", nil, fmt.Errorf("scratch under %s: %w", cfg.WorkDir, err)
	}
	cleanup := func() { os.RemoveAll(scratch) }
	args := append(append([]string{"materialise", "--out", scratch}, selectors...), item)
	cfg.logf(logDebug, "exec %s %s", gomountBinary, strings.Join(args, " "))
	pull := exec.Command(gomountBinary, args...)
	pull.Env = gomountEnv(cfg)
	pull.Stderr = os.Stderr
	pull.Stdout = nil // gomount's summary line is not ours to print
	if err := pull.Run(); err != nil {
		var ee *exec.ExitError
		if !errors.As(err, &ee) || ee.ExitCode() != 1 { // 1: nothing on the volume matched
			cleanup()
			return "", nil, fmt.Errorf("gomount materialise %s: %w", filepath.Base(item), err)
		}
	}
	return scratch, cleanup, nil
}

// ---- hayabusa ----------------------------------------------------------------------

// dirHasEvtx reports whether dir holds an .evtx anywhere below it.
func dirHasEvtx(dir string) bool {
	found := false
	filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if !d.IsDir() && strings.EqualFold(filepath.Ext(p), ".evtx") {
			found = true
			return fs.SkipAll
		}
		return nil
	})
	return found
}

// discoverHayabusa: every immediate subdirectory holding .evtx files is one
// item, and so is every disk image directly under the root (its event logs
// are pulled off the OS volume when the item runs); when the input root
// itself holds .evtx files directly, the root is the (single) item.
func discoverHayabusa(cfg *batchConfig) ([]string, error) {
	entries, err := os.ReadDir(cfg.InputDir)
	if err != nil {
		return nil, err
	}
	var items []string
	rootHasEvtx := false
	for _, e := range entries {
		p := filepath.Join(cfg.InputDir, e.Name())
		switch {
		case e.IsDir() && dirHasEvtx(p):
			items = append(items, p)
		case !e.IsDir() && isImageItem(p):
			items = append(items, p)
		case !e.IsDir() && strings.EqualFold(filepath.Ext(p), ".evtx"):
			rootHasEvtx = true
		}
	}
	if rootHasEvtx {
		items = append(items, cfg.InputDir)
	}
	sort.Strings(items)
	return items, nil
}

type hayabusaIndex struct {
	Timeline string `json:"timeline"`
	Records  int    `json:"records"`
}

// processHayabusa runs the baked hayabusa over one directory: `dfir-timeline`
// (hayabusa 4's one timeline command; csv-timeline and json-timeline are gone)
// as JSONL with the verbose profile so every detection carries its MITRE
// columns, timestamps in UTC. hayabusa refuses to overwrite its output, so a
// previous timeline is removed first. --quiet-errors: hayabusa saves an error
// log under its home's logs/, which is read-only in the image; without the
// flag an unreadable .evtx aborts the whole scan (exit 101) instead of being
// skipped. --enable-sacl-rules: hayabusa leaves out the rules that need file or
// registry auditing unless asked; whether a host had it is in its evidence, so
// the lane asks.
func processHayabusa(cfg *batchConfig, item, itemDir string, w io.Writer) (int, error) {
	// a disk image: its event logs come off the OS volume into scratch first,
	// the scratch tree is the directory hayabusa reads, and it goes after
	if st, err := os.Stat(item); err == nil && st.Mode().IsRegular() && isImageItem(item) {
		scratch, cleanup, err := stageImage(cfg, item, "--set", "winevt")
		if err != nil {
			return 0, err
		}
		defer cleanup()
		item = scratch
	}
	out := filepath.Join(itemDir, "timeline.jsonl")
	os.Remove(out)
	// an image with no Windows event logs (a Linux or Mac disk) is an empty
	// result, not a failure: hayabusa itself exits 1 on a tree with no .evtx
	if !dirHasEvtx(item) {
		cfg.logf(logInfo, "%s: no .evtx on the image", item)
		if f, err := os.Create(out); err == nil {
			f.Close()
		}
		return 0, json.NewEncoder(w).Encode(hayabusaIndex{Timeline: "timeline.jsonl", Records: 0})
	}
	args := []string{"dfir-timeline", "--directory", item, "--output", out, "--output-type", "jsonl",
		"--profile", cfg.env("PROFILE", "verbose"), "--no-wizard", "--enable-sacl-rules", "--utc", "--quiet", "--quiet-errors",
		"--rules", cfg.env("RULES", defaultHayabusaRules)}
	args = append(args, strings.Fields(cfg.env("ARGS", ""))...)
	code, err := runTool(cfg, hayabusaHome, hayabusaBinary, args...)
	if err != nil {
		return 0, fmt.Errorf("hayabusa: %w", err)
	}
	if code != 0 {
		return 0, fmt.Errorf("hayabusa exited %d", code)
	}
	// no detections leaves no output file: an empty timeline is still a result
	if _, err := os.Stat(out); err != nil {
		if f, cerr := os.Create(out); cerr == nil {
			f.Close()
		}
	}
	n := countLines(out)
	return n, json.NewEncoder(w).Encode(hayabusaIndex{Timeline: "timeline.jsonl", Records: n})
}

// ---- zircolite (Sigma rules over Windows, auditd and Sysmon-for-Linux logs) ------------

// zircoliteSource is one log family Zircolite reads off a host: the files
// that hold it (basename globs, at any depth), the input flags Zircolite
// takes for it, and the ruleset it runs.
type zircoliteSource struct {
	name     string   // the LogType each record carries: evtx | auditd | sysmon_linux
	globs    []string // basename globs; one Zircolite run per glob present
	flags    []string // Zircolite's input-format flags
	rulesEnv string   // the SIGNATURES_ZIRCOLITE_* variable naming its ruleset
	rules    string   // the baked default ruleset
}

var zircoliteSources = []zircoliteSource{
	// EVTX: Zircolite's own discovery (case-insensitive .evtx, compressed too)
	{name: "evtx", globs: []string{"*.evtx"}, rulesEnv: "WINDOWS_RULESET", rules: defaultZircoliteWindowsRules},
	// auditd: audit.log and its rotations (audit.log.1 …); its time field is `timestamp`
	{name: "auditd", globs: []string{"audit.log*"}, flags: []string{"--auditd-input", "--timefield", "timestamp"},
		rulesEnv: "LINUX_RULESET", rules: defaultZircoliteLinuxRules},
	// Sysmon for Linux writes to syslog (Debian family) or messages (RHEL
	// family); Zircolite reads its <Event> lines and skips every other daemon's
	{name: "sysmon_linux", globs: []string{"syslog*", "messages*"}, flags: []string{"--sysmon-linux-input"},
		rulesEnv: "LINUX_RULESET", rules: defaultZircoliteLinuxRules},
}

// zircoliteImageSelectors is what an image or a collection contributes: the
// Windows event logs and the Linux audit and syslog files, nothing else.
var zircoliteImageSelectors = []string{
	"--set", "winevt",
	"--select", "var/log/audit/*",
	"--select", "var/log/syslog*",
	"--select", "var/log/messages*",
}

// zircoliteLevels are the values SIGNATURES_ZIRCOLITE_MIN_LEVEL takes (Zircolite's --min-level).
var zircoliteLevels = map[string]bool{"": true, "informational": true, "low": true, "medium": true, "high": true, "critical": true}

// matchesGlob reports whether a file's base name matches glob, ignoring case
// for the .evtx extension (Windows names its logs in any case).
func matchesGlob(glob, name string) bool {
	if glob == "*.evtx" {
		return strings.EqualFold(filepath.Ext(name), ".evtx")
	}
	ok, _ := filepath.Match(glob, name)
	return ok
}

// zircoliteGlobsPresent returns, per log family, the globs that match a file
// somewhere under dir.
func zircoliteGlobsPresent(dir string) map[string][]string {
	found := map[string]map[string]bool{}
	filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		for _, src := range zircoliteSources {
			for _, g := range src.globs {
				if matchesGlob(g, d.Name()) {
					if found[src.name] == nil {
						found[src.name] = map[string]bool{}
					}
					found[src.name][g] = true
				}
			}
		}
		return nil
	})
	out := map[string][]string{}
	for _, src := range zircoliteSources {
		for _, g := range src.globs { // in the declared order
			if found[src.name][g] {
				out[src.name] = append(out[src.name], g)
			}
		}
	}
	return out
}

// zircoliteMatchesFile reports whether a file name is one Zircolite reads.
func zircoliteMatchesFile(name string) bool {
	for _, src := range zircoliteSources {
		for _, g := range src.globs {
			if matchesGlob(g, name) {
				return true
			}
		}
	}
	return false
}

// discoverZircolite: every immediate subdirectory holding a log Zircolite
// reads is one item (a host: a folder of .evtx, a Linux root tree or log
// folder), and so is every disk image and every UAC collection directly under
// the root (their logs are pulled off the volume when the item runs); when
// the root itself holds such logs directly, the root is an item too.
func discoverZircolite(cfg *batchConfig) ([]string, error) {
	if lvl := strings.ToLower(cfg.env("MIN_LEVEL", "")); !zircoliteLevels[lvl] {
		return nil, fmt.Errorf("%s_MIN_LEVEL: %q is not one of informational|low|medium|high|critical", cfg.Prefix, lvl)
	}
	switch src := zircoliteSourceMode(cfg); src {
	case "raw":
	case "records":
		return discoverRecords(cfg)
	default:
		return nil, fmt.Errorf("%s_SOURCE: %q is not raw or records", cfg.Prefix, src)
	}
	entries, err := os.ReadDir(cfg.InputDir)
	if err != nil {
		return nil, err
	}
	var items []string
	rootHasLogs := false
	for _, e := range entries {
		p := filepath.Join(cfg.InputDir, e.Name())
		switch {
		case e.IsDir() && len(zircoliteGlobsPresent(p)) > 0:
			items = append(items, p)
		case e.IsDir():
		case isImageItem(p):
			items = append(items, p)
		case archiveExt.MatchString(p) && isCollectionItem(cfg, p):
			items = append(items, p)
		case zircoliteMatchesFile(e.Name()):
			rootHasLogs = true
		}
	}
	if rootHasLogs {
		items = append(items, cfg.InputDir)
	}
	sort.Strings(items)
	return items, nil
}

// processZircolite runs the baked Zircolite over one host. An image or a
// collection has its Windows event logs and Linux audit/syslog files pulled
// into scratch first (and the scratch goes after). Each log family present
// runs with its ruleset: one Zircolite run per family and file glob, writing
// a detections-scope timeline (one JSON line per detection) that is copied
// into the record file with the family as LogType. A host with no log
// Zircolite reads is an empty result, not a failure.
func processZircolite(cfg *batchConfig, item, _ string, w io.Writer) (int, error) {
	if zircoliteSourceMode(cfg) == "records" {
		return processRecords(cfg, item, w)
	}
	tree := item
	if st, err := os.Stat(item); err == nil && st.Mode().IsRegular() {
		scratch, cleanup, err := stageImage(cfg, item, zircoliteImageSelectors...)
		if err != nil {
			return 0, err
		}
		defer cleanup()
		tree = scratch
	}
	// a Linux root tree's logs live under var/log: the Linux families read
	// there, not the whole root (a stray audit.log elsewhere is not the host's)
	linuxEvents := tree
	if st, err := os.Stat(filepath.Join(tree, "var", "log")); err == nil && st.IsDir() {
		linuxEvents = filepath.Join(tree, "var", "log")
	}
	eventsFor := func(src zircoliteSource) string {
		if src.name == "evtx" {
			return tree
		}
		return linuxEvents
	}
	// the globs present where each family is read: Zircolite fails a run
	// whose --file-pattern matches nothing, so only those run
	present := map[string][]string{}
	for dir := range map[string]bool{tree: true, linuxEvents: true} {
		for name, globs := range zircoliteGlobsPresent(dir) {
			for _, src := range zircoliteSources {
				if src.name == name && eventsFor(src) == dir {
					present[name] = globs
				}
			}
		}
	}
	if len(present) == 0 {
		cfg.logf(logInfo, "%s: no log Zircolite reads (.evtx, audit.log*, syslog*, messages*)", item)
		return 0, nil
	}
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	records := 0
	for _, src := range zircoliteSources {
		for i, glob := range present[src.name] {
			n, err := runZircolite(cfg, src, eventsFor(src), glob, fmt.Sprintf("%s-%d", src.name, i), enc)
			records += n
			if err != nil {
				return records, err
			}
		}
	}
	return records, nil
}

// runZircolite is one raw-mode Zircolite run over events for one log family
// and glob, the family's input flags and ruleset on the command line.
func runZircolite(cfg *batchConfig, src zircoliteSource, events, glob, tag string, enc *json.Encoder) (int, error) {
	rules := cfg.env("RULES", "") // an operator ruleset replaces both baked ones
	if rules == "" {
		rules = cfg.env(src.rulesEnv, src.rules)
	}
	args := []string{"--events", events}
	args = append(args, src.flags...)
	if src.name != "evtx" {
		args = append(args, "--file-pattern", glob)
	}
	args = append(args, "--ruleset", rules)
	return zircoliteRun(cfg, args, tag, map[string]any{"LogType": src.name},
		fmt.Sprintf("%s, %s", src.name, glob), enc)
}

// zircoliteRun runs Zircolite with args (its input and ruleset), writing a
// detections-scope timeline (one JSON line per detection) under the work dir,
// and copies its rows into enc with fields set on each; it returns the rows
// copied. Zircolite's exit 0 covers a run with and without detections; any
// other exit fails the item.
func zircoliteRun(cfg *batchConfig, args []string, tag string, fields map[string]any, label string, enc *json.Encoder) (int, error) {
	timeline := filepath.Join(cfg.WorkDir, ".zircolite-"+tag+".jsonl")
	os.Remove(timeline)
	defer os.Remove(timeline)
	args = append(append([]string(nil), args...), "--timeline", timeline, "--timeline-scope", "detections",
		"--nolog", "-q")
	if lvl := strings.ToLower(cfg.env("MIN_LEVEL", "")); lvl != "" {
		args = append(args, "--min-level", lvl)
	}
	args = append(args, strings.Fields(cfg.env("ARGS", ""))...)
	cfg.logf(logDebug, "exec %s %s", zircoliteBinary, strings.Join(args, " "))
	cmd := exec.Command(zircoliteBinary, args...)
	// Zircolite writes its rule-analysis cache and temporary files; the image
	// is read-only, so both go to the work dir (the cache is shared by every
	// run of the batch)
	cmd.Dir = cfg.WorkDir
	cmd.Env = append(os.Environ(), "TMPDIR="+cfg.WorkDir,
		"ZIRCOLITE_CACHE_DIR="+filepath.Join(cfg.WorkDir, ".zircolite-cache"))
	cmd.Stdout = os.Stderr
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			return 0, fmt.Errorf("zircolite (%s) exited %d", label, ee.ExitCode())
		}
		return 0, fmt.Errorf("zircolite: %w", err)
	}
	f, err := os.Open(timeline)
	if err != nil {
		return 0, nil // no detection: Zircolite may leave no file
	}
	defer f.Close()
	n := 0
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1024*1024), 64*1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var row map[string]any
		if err := json.Unmarshal([]byte(line), &row); err != nil {
			return n, fmt.Errorf("zircolite timeline: %w", err)
		}
		for k, v := range fields {
			row[k] = v
		}
		if err := enc.Encode(row); err != nil {
			return n, err
		}
		n++
	}
	return n, sc.Err()
}

// ---- zircolite records mode (Sigma over the Go parsers' records) -------------------------

// zircoliteSourceMode is SIGNATURES_ZIRCOLITE_SOURCE: raw (the logs
// themselves, Zircolite's own parsers) or records (what the Go parsers
// already emitted: <INPUT_DIR>/<sub-tool>/<asset>.jsonl).
func zircoliteSourceMode(cfg *batchConfig) string {
	return strings.ToLower(cfg.env("SOURCE", "raw"))
}

// recordsManifest is records.json, what sigma_records.py writes beside the
// rulesets: per target, the host platform it applies to, the parser
// sub-tools whose records it reads and its ruleset file.
type recordsManifest struct {
	Source   string          `json:"source"`
	Revision string          `json:"revision"`
	Targets  []recordsTarget `json:"targets"`
}

type recordsTarget struct {
	Name     string   `json:"name"`
	Platform string   `json:"platform"`
	Subtools []string `json:"subtools"`
	Ruleset  string   `json:"ruleset"`
	Rules    int      `json:"rules"`
}

// macOSParsers are the parser sub-tools only a Mac yields records for: an
// asset with records from one of them is a macOS host, any other a Linux one.
var macOSParsers = []string{"golaunchd", "gofsevents"}

func recordsRulesDir(cfg *batchConfig) string {
	return cfg.env("RECORDS_RULES", zircoliteRecordsRules)
}

func loadRecordsManifest(cfg *batchConfig) (recordsManifest, error) {
	var m recordsManifest
	path := filepath.Join(recordsRulesDir(cfg), "records.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		return m, fmt.Errorf("%s_RECORDS_RULES: %w", cfg.Prefix, err)
	}
	if err := json.Unmarshal(raw, &m); err != nil || len(m.Targets) == 0 {
		return m, fmt.Errorf("%s_RECORDS_RULES: %s is not a records manifest with targets", cfg.Prefix, path)
	}
	return m, nil
}

// discoverRecords: every evidence asset any target's parser wrote records
// for (<INPUT_DIR>/<sub-tool>/<asset>.jsonl, the Go lanes' flat layout) is
// one item, named after the asset. Only the sub-tool folders directly under
// the input are read: a collection's own tree below it is that collection's.
func discoverRecords(cfg *batchConfig) ([]string, error) {
	if cfg.env("RULES", "") != "" {
		return nil, fmt.Errorf("%s_RULES applies to raw mode; records mode reads %s_RECORDS_RULES", cfg.Prefix, cfg.Prefix)
	}
	m, err := loadRecordsManifest(cfg)
	if err != nil {
		return nil, err
	}
	if _, err := os.Stat(cfg.InputDir); err != nil {
		return nil, err
	}
	subtools := map[string]bool{}
	for _, t := range m.Targets {
		for _, s := range t.Subtools {
			subtools[s] = true
		}
	}
	assets := map[string]bool{}
	for s := range subtools {
		entries, err := os.ReadDir(filepath.Join(cfg.InputDir, s))
		if err != nil {
			continue // that parser wrote nothing here
		}
		for _, e := range entries {
			if !e.IsDir() && strings.HasSuffix(e.Name(), ".jsonl") {
				assets[strings.TrimSuffix(e.Name(), ".jsonl")] = true
			}
		}
	}
	var items []string
	for a := range assets {
		items = append(items, filepath.Join(cfg.InputDir, a))
	}
	sort.Strings(items)
	return items, nil
}

// processRecords runs every target of the asset's platform over the records
// its parsers wrote for the asset: one Zircolite run per (target, sub-tool),
// its ruleset already fitted to that sub-tool's native fields. Rows carry the
// target as LogType and the sub-tool as Parser.
func processRecords(cfg *batchConfig, item string, w io.Writer) (int, error) {
	m, err := loadRecordsManifest(cfg)
	if err != nil {
		return 0, err
	}
	asset := filepath.Base(item)
	has := func(subtool string) bool {
		st, err := os.Stat(filepath.Join(cfg.InputDir, subtool, asset+".jsonl"))
		return err == nil && st.Mode().IsRegular()
	}
	platform := "linux"
	for _, p := range macOSParsers {
		if has(p) {
			platform = "macos"
		}
	}
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	records := 0
	for _, t := range m.Targets {
		if t.Platform != platform || t.Rules == 0 {
			continue
		}
		for _, s := range t.Subtools {
			if !has(s) {
				continue
			}
			args := []string{"--events", filepath.Join(cfg.InputDir, s), "--jsonl",
				"--file-pattern", asset + ".jsonl", "--timefield", "EventTime",
				"--ruleset", filepath.Join(recordsRulesDir(cfg), t.Ruleset)}
			n, err := zircoliteRun(cfg, args, t.Name+"-"+s, map[string]any{"LogType": t.Name, "Parser": s},
				t.Name+", "+s, enc)
			records += n
			if err != nil {
				return records, err
			}
		}
	}
	return records, nil
}

// ---- UAC collections ---------------------------------------------------------------------

// archiveExt matches the containers a UAC collection comes in — what UAC
// writes with `--output-format tar|zip`: a gzip'd or plain tar, or a zip. A
// name makes a CANDIDATE; gomount identify decides by content, since a zip of
// anything else wears the same extension. UAC's acquisition-log sidecar
// (uac-<host>-<os>-<ts>.log) never matches.
var archiveExt = regexp.MustCompile(`(?i)\.(tar\.gz|tgz|tar|zip)$`)

// collectionFSType is what gomount identify calls a UAC collection's root
// volume: the host's files under [root]/.
const collectionFSType = "uac"

// gomountEnv is the environment of a gomount child: TMPDIR is the work dir,
// because gomount decompresses a gzip'd collection once into a spool under
// it while it reads the archive, and the container's /tmp is a small tmpfs.
func gomountEnv(cfg *batchConfig) []string {
	return append(os.Environ(), "TMPDIR="+cfg.WorkDir)
}

// identifyCollection asks gomount whether archive is a UAC collection: its
// identify resolves one as two volumes, the host's files a volume of fstype
// `uac`. gomount's first stderr line rides the error, so a skipped
// candidate says why.
func identifyCollection(cfg *batchConfig, archive string) (bool, error) {
	cmd := exec.Command(gomountBinary, "identify", archive)
	cmd.Env = gomountEnv(cfg)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		if line, _, _ := strings.Cut(strings.TrimSpace(stderr.String()), "\n"); line != "" {
			return false, fmt.Errorf("%w: %s", err, line)
		}
		return false, err
	}
	var doc struct {
		Volumes []struct {
			FSType string `json:"fstype"`
		} `json:"volumes"`
	}
	if err := json.Unmarshal(out, &doc); err != nil {
		return false, fmt.Errorf("identify output: %w", err)
	}
	for _, v := range doc.Volumes {
		if v.FSType == collectionFSType {
			return true, nil
		}
	}
	return false, nil
}

// isCollectionItem reports whether an archive candidate is a UAC collection
// item. One whose record file exists was confirmed when it was processed, so
// it is taken without a second identify (which would decompress a gzip'd
// collection again only for the batch loop to skip it); under FORCE every
// candidate is identified afresh. A candidate that is not a collection, or
// that identify cannot read, is reported and left out.
func isCollectionItem(cfg *batchConfig, archive string) bool {
	record := filepath.Join(cfg.OutDir, batchItemName(cfg.InputDir, archive), cfg.Tool+"."+formatExt(cfg.Format))
	if !cfg.Force {
		if st, err := os.Stat(record); err == nil && st.Mode().IsRegular() {
			return true
		}
	}
	ok, err := identifyCollection(cfg, archive)
	switch {
	case err != nil:
		cfg.logf(logWarn, "%s: not readable as a UAC collection (%v) — skipped", archive, err)
	case !ok:
		cfg.logf(logInfo, "%s: not a UAC collection — skipped", archive)
	}
	return ok && err == nil
}

// ---- scan (gomount stream | goyara) -----------------------------------------------------

// discoverScan: every disk image under the input root, and every UAC
// collection — an archive candidate gomount identify confirms. A collection
// is streamed like an image: gomount reads its [root]/ tree as the root
// volume.
func discoverScan(cfg *batchConfig) ([]string, error) {
	files, err := walkFiles(cfg, cfg.InputDir)
	if err != nil {
		return nil, err
	}
	var items []string
	for _, p := range files {
		switch {
		case isImageItem(p):
			items = append(items, p)
		case archiveExt.MatchString(p) && isCollectionItem(cfg, p):
			items = append(items, p)
		}
	}
	return items, nil
}

// processScan streams every file of one image's volume — or a UAC
// collection's [root]/ tree — out of gomount and through goyara in-process,
// writing goyara's hit records to w. Exit 2, of gomount or of goyara (it
// finished, but some files could not be read), is a warning, not a failure.
func processScan(cfg *batchConfig, item, _ string, w io.Writer) (int, error) {
	mountArgs := []string{"stream"}
	if f := cfg.env("FILTER", ""); f != "" {
		mountArgs = append(mountArgs, "--filter", f)
	}
	if v := cfg.env("VOLUME", "0"); v != "0" {
		if _, err := strconv.Atoi(v); err != nil {
			return 0, fmt.Errorf("%s_VOLUME: %q is not a number", cfg.Prefix, v)
		}
		mountArgs = append(mountArgs, "--volume", v)
	}
	mountArgs = append(mountArgs, item)
	scanArgs := []string{"--rules", cfg.env("RULES", defaultYaraRules), "--json", "-",
		"--max-bytes", cfg.env("MAX_BYTES", "33554432")}
	scanArgs = append(scanArgs, strings.Fields(cfg.env("ARGS", ""))...)

	cfg.logf(logDebug, "exec %s %s | %s %s", gomountBinary, strings.Join(mountArgs, " "), goyaraBinary, strings.Join(scanArgs, " "))
	mount := exec.Command(gomountBinary, mountArgs...)
	mount.Env = gomountEnv(cfg) // a gzip'd collection spools on the work dir
	scan := exec.Command(goyaraBinary, scanArgs...)
	mount.Stderr = os.Stderr
	scan.Stderr = os.Stderr
	pipe, err := mount.StdoutPipe()
	if err != nil {
		return 0, err
	}
	scan.Stdin = pipe
	// goyara's records are counted on the way into the record file
	counter := &lineCounter{w: w}
	scan.Stdout = counter
	if err := mount.Start(); err != nil {
		return 0, fmt.Errorf("gomount: %w", err)
	}
	if err := scan.Start(); err != nil {
		mount.Process.Kill()
		mount.Wait()
		return 0, fmt.Errorf("goyara: %w", err)
	}
	scanErr := scan.Wait()
	mountErr := mount.Wait()
	if mountErr != nil {
		if exitErr, ok := mountErr.(*exec.ExitError); ok && exitErr.ExitCode() == 2 {
			cfg.logf(logWarn, "%s: gomount could not read every file (exit 2); the hits in what it read are kept", item)
		} else {
			return counter.n, fmt.Errorf("gomount stream: %w", mountErr)
		}
	}
	if scanErr != nil {
		if exitErr, ok := scanErr.(*exec.ExitError); ok && exitErr.ExitCode() == 2 {
			cfg.logf(logWarn, "%s: goyara could not read every file (exit 2); the hits it found are kept", item)
		} else {
			return counter.n, fmt.Errorf("goyara: %w", scanErr)
		}
	}
	return counter.n, nil
}

// lineCounter passes bytes through to w while counting newline-terminated lines.
type lineCounter struct {
	w io.Writer
	n int
}

func (c *lineCounter) Write(p []byte) (int, error) {
	c.n += strings.Count(string(p), "\n")
	return c.w.Write(p)
}

// ---- entry -----------------------------------------------------------------------

// passthroughPath resolves argv[0] of a pass-through call to the executable to
// exec. The bare name `hayabusa` is the baked binary, which is not on PATH.
func passthroughPath(name string) (string, error) {
	switch name {
	case "hayabusa":
		name = hayabusaBinary
	case "zircolite":
		name = zircoliteBinary
	}
	return exec.LookPath(name)
}

// passthroughEnv prepares a pass-through tool's process. Zircolite writes its
// log (and, unless told otherwise, its outputs) into its working directory,
// and the image's / is read-only: it runs from the temp dir ($TMPDIR, else
// /tmp, the run's tmpfs), with its rule cache there too unless one is set.
// Every other tool runs as it is.
func passthroughEnv(path string, env []string) ([]string, error) {
	if path != zircoliteBinary {
		return env, nil
	}
	dir := os.TempDir()
	if err := os.Chdir(dir); err != nil {
		return nil, err
	}
	for _, kv := range env {
		if strings.HasPrefix(kv, "ZIRCOLITE_CACHE_DIR=") {
			return env, nil
		}
	}
	return append(env, "ZIRCOLITE_CACHE_DIR="+filepath.Join(dir, ".zircolite-cache")), nil
}

func usage() {
	fmt.Fprint(os.Stderr, "usage: signatures-entry yara|suricata|hayabusa|scan|zircolite        (env-driven batch)\n"+
		"       signatures-entry <yara|suricata|hayabusa|zircolite|gomount|goyara|/opt/dxdfir/scan-list.sh|sh> <args...>   (pass-through)\n"+
		"       signatures-entry --version | --print-contract\n")
}

func main() {
	args := os.Args[1:]
	if len(args) == 1 {
		switch strings.TrimLeft(args[0], "-") {
		case "version":
			fmt.Printf("signatures %s\n", version)
			os.Exit(0)
		case "print-contract":
			io.WriteString(os.Stdout, contractYML)
			os.Exit(0)
		}
		if t, ok := subtools[args[0]]; ok {
			os.Exit(runBatch(t, os.Getenv, os.Stdout))
		}
	}
	if len(args) > 0 && passthrough[args[0]] {
		path, err := passthroughPath(args[0])
		if err == nil {
			var env []string
			if env, err = passthroughEnv(path, os.Environ()); err == nil {
				err = syscall.Exec(path, args, env)
			}
		}
		fmt.Fprintf(os.Stderr, "signatures-entry: exec %s: %v\n", args[0], err)
		os.Exit(1)
	}
	usage()
	msg := "no sub-tool named (yara|suricata|hayabusa|scan|zircolite)"
	if len(args) > 0 {
		msg = fmt.Sprintf("%q is neither a sub-tool nor an allowed pass-through tool", args[0])
	}
	enc := json.NewEncoder(os.Stdout)
	enc.Encode(batchSummary{Tool: "signatures", Version: version, Status: "config_error", Outputs: []string{}, Error: msg, Exit: 2})
	os.Exit(2)
}
