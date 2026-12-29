package main

import (
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
)

// itemsIn maps each output folder to the file whose results it holds.
func itemsIn(t *testing.T, out string) map[string]string {
	t.Helper()
	dirs, err := os.ReadDir(out)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, d := range dirs {
		e, _ := holds(filepath.Join(out, d.Name()))
		got[d.Name()] = strings.TrimPrefix(e.Source+":"+e.Item, ":")
	}
	return got
}

// hashed is what follows the name of an item whose own name was taken.
var hashed = regexp.MustCompile(`-[0-9a-f]{8}$`)

func TestWithoutExt(t *testing.T) {
	for path, want := range map[string]string{
		"web01.E01": "web01", "web01.vmdk": "web01", "WEB01.VHDX": "WEB01", "disk.raw.001": "disk",
		"uac-web01-linux-20260101000000.tar.gz": "uac-web01-linux-20260101000000",
		"uac-web01-linux-20260101000000.tgz":    "uac-web01-linux-20260101000000",
		"uac-web01-linux-20260101000000.zip":    "uac-web01-linux-20260101000000",
		"site-b/host9.img":                      "site-b/host9",
		"laptop.v1.2.img":                       "laptop.v1.2",
		"dc01.corp.local.E01":                   "dc01.corp.local",
		"a.img/disk.dd":                         "a.img/disk",
		".img":                                  ".img",
		"no extension":                          "no extension",
	} {
		if got := withoutExt(path); got != want {
			t.Errorf("withoutExt(%q) = %q, want %q", path, got, want)
		}
	}
}

func TestNoFolderHasAnExtension(t *testing.T) {
	fakeSlopmop(t, "save")
	in, out := t.TempDir(), t.TempDir()
	for _, name := range []string{"dc01.E01", "file server.vhdx", "site-b/host9.img", "web-vm/web.vmdk"} {
		write(t, filepath.Join(in, name), []byte("x"))
	}
	write(t, filepath.Join(in, "uac-web01-linux-20260101000000.tar"), tarOf(t, "uac.log"))
	if code, s := batchRun(t, in, out, nil); code != 0 || s.Processed != 5 {
		t.Fatalf("code %d, summary %+v", code, s)
	}
	want := map[string]string{
		"dc01": "dc01.E01", "file_server": "file server.vhdx", "site-b_host9": "site-b/host9.img",
		"web-vm_web": "web-vm/web.vmdk", "uac-web01-linux-20260101000000": "uac-web01-linux-20260101000000.tar",
	}
	if got := itemsIn(t, out); !reflect.DeepEqual(got, want) {
		t.Errorf("folders %v, want %v", got, want)
	}
}

// Two images of one name each keep their results, in one run, in the runs over
// two trees into one output root, and on every run after.
func TestNamesakesShareNoFolder(t *testing.T) {
	fakeSlopmop(t, "save")
	disk, vm, out := t.TempDir(), t.TempDir(), t.TempDir()
	write(t, filepath.Join(disk, "web01.E01"), []byte("x"))
	write(t, filepath.Join(disk, "web01.vmdk"), []byte("xx"))
	write(t, filepath.Join(vm, "web01.E01"), []byte("xxx"))
	var first map[string]string
	for i, force := range []string{"0", "0", "1"} {
		_, a := batchRun(t, disk, out, map[string]string{"SLOPMOP_SOURCE": "disk", "SLOPMOP_FORCE": force})
		_, b := batchRun(t, vm, out, map[string]string{"SLOPMOP_SOURCE": "vm", "SLOPMOP_FORCE": force})
		if done, want := a.Processed+b.Processed, []int{3, 0, 3}[i]; done != want {
			t.Errorf("round %d read %d items, want %d", i, done, want)
		}
		got := itemsIn(t, out)
		if first == nil {
			first = got
		}
		if !reflect.DeepEqual(got, first) {
			t.Errorf("round %d moved an item: %v, was %v", i, got, first)
		}
	}
	if len(first) != 3 || first["web01"] != "disk:web01.E01" {
		t.Fatalf("folders %v", first)
	}
	for name := range first {
		if name != "web01" && !hashed.MatchString(name) {
			t.Errorf("folder %q", name)
		}
	}
}

// An item keeps its folder when a namesake that sorts before it arrives.
func TestALaterNamesakeTakesNoFolder(t *testing.T) {
	fakeSlopmop(t, "save")
	in, out := t.TempDir(), t.TempDir()
	write(t, filepath.Join(in, "web01.vmdk"), []byte("x"))
	batchRun(t, in, out, nil)
	write(t, filepath.Join(in, "web01.E01"), []byte("x"))
	if _, s := batchRun(t, in, out, nil); s.Processed != 1 || s.Skipped != 1 {
		t.Errorf("summary %+v", s)
	}
	if got := itemsIn(t, out); len(got) != 2 || got["web01"] != "web01.vmdk" {
		t.Errorf("folders %v", got)
	}
}

// The results of one image are never shown for the image put in its place.
func TestAChangedImageIsReadAgain(t *testing.T) {
	argv := fakeSlopmop(t, "save")
	in, out := t.TempDir(), t.TempDir()
	image := filepath.Join(in, "web01.img")
	writeAt(t, image, []byte("one"), 9)
	batchRun(t, in, out, nil)
	for _, change := range []func(){
		func() { writeAt(t, image, []byte("three"), 9) },
		func() { writeAt(t, image, []byte("seven"), 10) },
	} {
		change()
		if _, s := batchRun(t, in, out, nil); s.Processed != 1 || s.Skipped != 0 {
			t.Errorf("a changed image was not read: %+v", s)
		}
		if _, s := batchRun(t, in, out, nil); s.Processed != 0 || s.Skipped != 1 {
			t.Errorf("an unchanged image was read: %+v", s)
		}
	}
	if ran := readLines(t, argv); len(ran) != 3*2 {
		t.Errorf("slopmop ran %d times, want 3", len(ran)/2)
	}
	if got := itemsIn(t, out); len(got) != 1 {
		t.Errorf("folders %v", got)
	}
}
