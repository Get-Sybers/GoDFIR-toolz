package main

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Get-Sybers/gopinfo/framework"
	"github.com/Get-Sybers/gopinfo/toolkit"
)

// recordFile is the file of an item's folder that is written last.
const recordFile = "slopmop.jsonl"

// maxFolder is what toolkit.FoldName leaves whole, in bytes.
const maxFolder = 200

// containerExt matches the extension of every container an item comes in.
var containerExt = regexp.MustCompile(`(?i)\.(e01|ex01|raw|dd|img|vmdk|vhd|vhdx|qcow2|qcow|vdi|dmg|sparseimage|aff4|001|bin|tar|tgz|gz|zip)$`)

// evidence says which file a folder holds the results of.
type evidence struct {
	// Source is SLOPMOP_SOURCE: the same path in two trees is two files.
	Source   string `json:"source,omitempty"`
	Item     string `json:"item,omitempty"`
	Size     int64  `json:"size"`
	Modified string `json:"modified,omitempty"`
}

func (e evidence) sameFile(o evidence) bool { return e.Source == o.Source && e.Item == o.Item }

// evidenceOf describes the file at path.
func evidenceOf(cfg *framework.Config, path string) (evidence, error) {
	st, err := os.Stat(path)
	if err != nil {
		return evidence{}, err
	}
	rel, err := filepath.Rel(cfg.InputDir, path)
	if err != nil {
		return evidence{}, err
	}
	return evidence{
		Source: cfg.Env("SOURCE", ""), Item: filepath.ToSlash(rel),
		Size: st.Size(), Modified: st.ModTime().UTC().Format(time.RFC3339Nano),
	}, nil
}

// holds reads whose results dir holds; none where no run ended there.
func holds(dir string) (evidence, bool) {
	f, err := os.Open(filepath.Join(dir, recordFile))
	if err != nil {
		return evidence{}, false
	}
	defer f.Close()
	line, err := bufio.NewReader(f).ReadBytes('\n')
	var first struct{ Run evidence }
	if err != nil || json.Unmarshal(line, &first) != nil || first.Run.Item == "" {
		return evidence{}, false
	}
	return first.Run, true
}

// withoutExt drops the extensions of a container from the name of a file:
// web01.E01, disk.raw.001 and uac-web01.tar.gz are web01, disk and uac-web01.
func withoutExt(path string) string {
	dir, name := filepath.Split(path)
	for {
		stem := containerExt.ReplaceAllString(name, "")
		if stem == name || strings.Trim(stem, ".") == "" {
			return dir + name
		}
		name = stem
	}
}

// folders are the names an item can have, in the order they are tried: its own
// without the extension, then with more and more of a hash of where it lies.
func folders(root, path string, e evidence) []string {
	name := toolkit.FoldName(root, withoutExt(path))
	sum := sha256.Sum256([]byte(e.Source + "\x00" + e.Item))
	hash := hex.EncodeToString(sum[:])
	out := []string{name}
	for _, n := range []int{8, 32, len(hash)} {
		end := min(len(name), maxFolder-1-n)
		for end > 0 && end < len(name) && !utf8.RuneStart(name[end]) {
			end--
		}
		out = append(out, name[:end]+"-"+hash[:n])
	}
	return out
}

// place gives every item the folder its results go to and returns the items
// under the names of their folders, which is how the framework names them. An
// item keeps the folder that holds its results; no other one is given a folder
// that holds the results of a file, so none is skipped for the results of its
// namesake or written over them. Results of a file that has changed since are
// no longer taken for its own.
func (b *batch) place(cfg *framework.Config, paths []string) ([]string, error) {
	b.paths = map[string]string{}
	names := make([]string, len(paths))
	files := make([]evidence, len(paths))
	taken := map[string]bool{}
	for i, path := range paths {
		e, err := evidenceOf(cfg, path)
		if err != nil {
			return nil, err
		}
		files[i] = e
		for _, name := range folders(cfg.InputDir, path, e) {
			was, done := holds(filepath.Join(cfg.OutDir, name))
			if !done || !was.sameFile(e) {
				continue
			}
			names[i], taken[name] = name, true
			if was != e {
				cfg.Logf(framework.LogInfo, "%s has changed since it was read: reading it again", path)
				if err := os.Remove(filepath.Join(cfg.OutDir, name, recordFile)); err != nil && !errors.Is(err, fs.ErrNotExist) {
					return nil, err
				}
			}
			break
		}
	}
	for i, path := range paths {
		if names[i] != "" {
			continue
		}
		for _, name := range folders(cfg.InputDir, path, files[i]) {
			if _, done := holds(filepath.Join(cfg.OutDir, name)); !done && !taken[name] {
				names[i], taken[name] = name, true
				break
			}
		}
		if names[i] == "" {
			return nil, errors.New("no folder is free for " + path)
		}
	}
	items := make([]string, len(paths))
	for i, name := range names {
		items[i] = filepath.Join(cfg.InputDir, name)
		b.paths[items[i]] = paths[i]
	}
	return items, nil
}
