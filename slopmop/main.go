// slopmop-run — the env-driven batch entrypoint of get-sybers/slopmop.
//
// slopMop reads one folder or one image per invocation and prints a report.
// This static Go entrypoint gives the image the framework's self-orchestration
// (docs/framework 03/04). With no arguments it reads the SLOPMOP_* block, finds
// every disk image and every UAC collection under the input tree, runs slopmop
// once ON each (`-m`, read-only, nothing mounted, nothing exported), and prints
// one JSON summary line. With arguments it execs the slopmop binary with that
// argv verbatim — the debug pass-through.
//
// Per item the folder holds the twelve files slopmop saves, plus slopmop.jsonl:
// the rows of those files as one record per line (records.go), which marks the
// item done and says which file it was read from (items.go).
package main

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"syscall"

	"github.com/Get-Sybers/gomount/uac"
	"github.com/Get-Sybers/gopinfo/diskimage"
	"github.com/Get-Sybers/gopinfo/framework"
)

// contractYML is the checked-in contract, embedded so `--print-contract` makes
// the interface discoverable from the binary alone.
//
//go:embed contract.yml
var contractYML string

// version is the per-image version. The Dockerfile stamps it with
// `-ldflags "-X main.version=${TOOL_VERSION}"` so the binary and the
// org.opencontainers.image.version label carry the same value.
var version = "0.0.0-dev"

// slopmopBinary is the slopmop executable the runner drives; a test points it
// at a stand-in.
var slopmopBinary = "/slopmop"

const (
	// wholeImage is the folder read when SLOPMOP_FOLDER names none: every volume.
	wholeImage = "/"
	// hostVolume is the volume of a UAC collection that holds the host's own
	// files. The other one is the collector's output, which no agent wrote.
	hostVolume = "[root]:"
	// storeFile is the last file slopmop gives its name: it saves all twelve or none.
	storeFile = "knowledge.db"
)

// savedFiles are what slopmop writes to the folder of an item.
var savedFiles = []string{
	"report.txt", "report.md", "report.html", "files.csv", "trace.json", "intents.csv",
	"findings.csv", "findings.json", "targeted.json", "exposure.csv", "report.json", storeFile,
}

// passed are the variables handed to slopmop as the option of the same name.
var passed = []struct{ suffix, option string }{
	{"START", "-start"},
	{"STOP", "-stop"},
	{"INTELFILE", "-intelfile"},
	{"CORES", "-cores"},
	{"MEMORY", "-memory"},
}

// batch is one run over the input tree.
type batch struct {
	// paths are the files of the items, by the name place gives each.
	paths map[string]string
	// incomplete lists the items slopmop saved and could not read all of.
	incomplete []framework.Failure
}

// summary is the framework's line, plus the items that were read in part.
type summary struct {
	framework.Summary
	Incomplete []framework.Failure `json:"incomplete,omitempty"`
}

func (b *batch) tool() framework.Tool {
	return framework.Tool{
		Name:    "slopmop",
		Formats: []string{"json"},
		Discover: func(cfg *framework.Config) ([]string, error) {
			paths, err := discover(cfg)
			if err != nil {
				return nil, err
			}
			return b.place(cfg, paths)
		},
		Process: b.process,
	}
}

// isCollection reports whether p is a UAC collection, by content alone.
func isCollection(p string) bool {
	f, err := os.Open(p)
	if err != nil {
		return false
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return false
	}
	_, ok := uac.Detect(f, st.Size())
	return ok
}

// discover lists every disk image and UAC collection below the input root, and
// has slopmop check the options first: a wrong one is a config error, not a
// failure of each item.
func discover(cfg *framework.Config) ([]string, error) {
	if err := checkOptions(cfg); err != nil {
		return nil, err
	}
	var items []string
	err := filepath.WalkDir(cfg.InputDir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if p == cfg.InputDir {
				return err
			}
			cfg.Logf(framework.LogWarn, "skipping unreadable %s: %v", p, err)
			if d != nil && d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() || diskimage.ImagePart.MatchString(p) {
			return nil
		}
		if diskimage.IsImageItem(p) || isCollection(p) {
			items = append(items, p)
		}
		return nil
	})
	sort.Strings(items)
	return items, err
}

// options is the argv of the variables that are set.
func options(cfg *framework.Config) []string {
	var args []string
	for _, o := range passed {
		if v := cfg.Env(o.suffix, ""); v != "" {
			args = append(args, o.option, v)
		}
	}
	return args
}

// checkOptions runs slopmop with the options of the batch over an empty folder.
func checkOptions(cfg *framework.Config) error {
	args := options(cfg)
	if len(args) == 0 {
		return nil
	}
	dir, err := os.MkdirTemp(cfg.WorkDir, "check-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	empty := filepath.Join(dir, "in")
	if err := os.Mkdir(empty, 0o700); err != nil {
		return err
	}
	args = append(args, "-inputdir", empty, "-outdir", filepath.Join(dir, "out"), "report", "summary")
	if _, why := runSlopmop(cfg, args, io.Discard); why != "" {
		return errors.New(why)
	}
	return nil
}

// folderOf is the folder slopmop reads in item. Of a collection it is one of
// the host's files, unless the operator named the volume.
func folderOf(cfg *framework.Config, item string) string {
	folder := cfg.Env("FOLDER", wholeImage)
	if !strings.Contains(folder, ":") && isCollection(item) {
		return hostVolume + folder
	}
	return folder
}

// runSlopmop runs the binary and returns its exit code with the error it
// printed. A gzip'd collection is unpacked into TMPDIR, so that is the work dir.
func runSlopmop(cfg *framework.Config, args []string, out io.Writer) (int, string) {
	var said bytes.Buffer
	cmd := exec.Command(slopmopBinary, args...)
	cmd.Env = append(os.Environ(), "TMPDIR="+cfg.WorkDir)
	cmd.Stdout = out
	cmd.Stderr = io.MultiWriter(out, &said)
	err := cmd.Run()
	if err == nil {
		return 0, ""
	}
	if _, why, found := strings.Cut("\n"+said.String(), "\nerror: "); found {
		return cmd.ProcessState.ExitCode(), strings.TrimSpace(why)
	}
	return cmd.ProcessState.ExitCode(), err.Error()
}

// process runs slopmop on one item and writes its rows to w. A run that could
// not read all of an image saves what it did read and then fails: that item is
// kept, and named in the summary.
func (b *batch) process(cfg *framework.Config, name, itemDir string, w io.Writer) (int, error) {
	item := b.paths[name]
	from, err := evidenceOf(cfg, item)
	if err != nil {
		return 0, err
	}
	cfg.Logf(framework.LogInfo, "reading %s into %s", item, itemDir)
	for _, name := range savedFiles {
		if err := os.Remove(filepath.Join(itemDir, name)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return 0, err
		}
	}
	progress := "shown"
	if cfg.Quiet() {
		progress = "hidden"
	}
	folder := folderOf(cfg, item)
	args := append([]string{"-m", item, "-inputdir", folder, "-outdir", itemDir, "-progress", progress}, options(cfg)...)
	_, why := runSlopmop(cfg, append(args, "report", "summary"), os.Stderr)
	if _, err := os.Stat(filepath.Join(itemDir, storeFile)); err != nil {
		if why == "" {
			why = "saved no " + storeFile
		}
		return 0, fmt.Errorf("slopmop: %s", why)
	}
	// slopmop keeps its files to their owner, here the container's user. They
	// are as readable as the output of every other lane, slopmop.jsonl included.
	for _, name := range savedFiles {
		if err := os.Chmod(filepath.Join(itemDir, name), 0o644); err != nil {
			return 0, err
		}
	}
	n, err := writeRecords(w, itemDir, scope{
		Version: version, evidence: from, Folder: folder,
		Start: cfg.Env("START", ""), Stop: cfg.Env("STOP", ""), Incomplete: why,
	})
	if err == nil && why != "" {
		b.incomplete = append(b.incomplete, framework.Failure{Item: item, Error: why})
		cfg.Logf(framework.LogWarn, "%s was not read whole: %s", item, why)
	}
	return n, err
}

// run is the batch: the framework's, with each failure under the name of its
// file, and an item that was read in part ending it as partial.
func run(getenv func(string) string, stdout io.Writer) int {
	var b batch
	var line bytes.Buffer
	code := framework.Run(b.tool(), framework.Options{Version: version, Contract: contractYML}, getenv, &line)
	var sum summary
	if json.Unmarshal(line.Bytes(), &sum) != nil {
		_, _ = stdout.Write(line.Bytes())
		return code
	}
	for i, f := range sum.Failures {
		sum.Failures[i].Item = b.paths[f.Item]
	}
	if len(b.incomplete) > 0 {
		sum.Incomplete = b.incomplete
		sum.Status, sum.Exit = "partial", 3
	}
	enc := json.NewEncoder(stdout)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(sum); err != nil {
		fmt.Fprintf(os.Stderr, "slopmop: write summary: %v\n", err)
		return 2
	}
	return sum.Exit
}

func main() {
	if len(os.Args) == 1 {
		os.Exit(run(os.Getenv, os.Stdout))
	}
	framework.Entry((&batch{}).tool(), framework.Options{Version: version, Contract: contractYML})
	// Any other argument is slopmop's own: hand the argv to the binary unchanged.
	argv := append([]string{"slopmop"}, os.Args[1:]...)
	if err := syscall.Exec(slopmopBinary, argv, os.Environ()); err != nil {
		fmt.Fprintf(os.Stderr, "slopmop-run: exec %s: %v\n", slopmopBinary, err)
		os.Exit(1)
	}
}
