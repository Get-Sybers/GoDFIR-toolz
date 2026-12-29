package main

import (
	"bufio"
	"bytes"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"
)

// maxText is the most bytes of one value a record holds. A row can list every
// file of an image; a shipper reads a line whole and an index refuses a term
// past 32 KiB. The saved files hold every value uncut.
const maxText = 32000

// scope says what a run read: the first record of every item.
type scope struct {
	Version string `json:"version"`
	evidence
	Folder     string `json:"folder"`
	Start      string `json:"start,omitempty"`
	Stop       string `json:"stop,omitempty"`
	Incomplete string `json:"incomplete,omitempty"`
}

// field is one member of a row, in the order slopmop writes them.
type field struct {
	key   string
	value json.RawMessage
}

type row []field

func (r row) text(key string) string {
	for _, f := range r {
		if f.key == key {
			var s string
			_ = json.Unmarshal(f.value, &s)
			return s
		}
	}
	return ""
}

func (r row) has(keys ...string) bool {
	for _, f := range r {
		for _, k := range keys {
			if f.key == k {
				return true
			}
		}
	}
	return false
}

// shows are the members of a trace row that say its file shows something.
// Every file of an image has a row; the rest are in trace.json alone.
var shows = []string{"intent", "tools", "tactics", "transforms", "activities", "outputs", "asks", "asked", "indicators", "intel"}

// numbers are the columns of the CSV files that hold a count.
var numbers = map[string]bool{"size": true, "lines": true, "count": true, "seconds": true, "asked": true}

// writeRecords writes the rows slopmop saved in dir as JSON Lines:
// {"class":"finding","finding":{…}}, each row under the name of its class, a
// value that does not apply left out.
func writeRecords(w io.Writer, dir string, about scope) (int, error) {
	out := bufio.NewWriter(w)
	n := 0
	add := func(class string, r row) error {
		n++
		return writeRecord(out, class, r)
	}
	first, err := json.Marshal(about)
	if err != nil {
		return 0, err
	}
	run, err := parseRow(first)
	if err != nil {
		return 0, err
	}
	if err := add("run", run); err != nil {
		return n, err
	}
	shown := map[string]bool{}
	sources := []struct {
		class, file string
		read        func(path string, each func(row) error) error
		keep        func(row) bool
	}{
		// The report's other two sections are the targeted and the exposure class again.
		{"report", "report.json", readJSON, func(r row) bool {
			s := r.text("section")
			return s != "targeted" && s != "exposure"
		}},
		{"intent", "intents.csv", readCSV, nil},
		{"finding", "findings.json", readJSON, nil},
		{"targeted", "targeted.json", readJSON, nil},
		{"exposure", "exposure.csv", readCSV, nil},
		{"trace", "trace.json", readJSON, func(r row) bool {
			if !r.has(shows...) {
				return false
			}
			shown[r.text("name")] = true
			return true
		}},
		{"file", "files.csv", readCSV, func(r row) bool { return shown[r.text("name")] }},
	}
	for _, s := range sources {
		err := s.read(filepath.Join(dir, s.file), func(r row) error {
			if s.keep != nil && !s.keep(r) {
				return nil
			}
			return add(s.class, r)
		})
		if err != nil {
			return n, fmt.Errorf("%s: %w", s.file, err)
		}
	}
	return n, out.Flush()
}

// writeRecord writes one line; `cut` names the values it holds the beginning of.
func writeRecord(w *bufio.Writer, class string, r row) error {
	var cut []string
	fmt.Fprintf(w, `{"class":%q,%q:{`, class, class)
	for i, f := range r {
		value, shorter, err := shorten(f.value)
		if err != nil {
			return err
		}
		if shorter {
			cut = append(cut, f.key)
		}
		if i > 0 {
			w.WriteByte(',')
		}
		key, err := json.Marshal(f.key)
		if err != nil {
			return err
		}
		w.Write(key)
		w.WriteByte(':')
		w.Write(value)
	}
	w.WriteByte('}')
	if len(cut) > 0 {
		names, err := json.Marshal(cut)
		if err != nil {
			return err
		}
		w.WriteString(`,"cut":`)
		w.Write(names)
	}
	_, err := w.WriteString("}\n")
	return err
}

// shorten cuts a string to maxText, between two characters; any other value is whole.
func shorten(v json.RawMessage) (json.RawMessage, bool, error) {
	if len(v) <= maxText || v[0] != '"' {
		return v, false, nil
	}
	var s string
	if err := json.Unmarshal(v, &s); err != nil {
		return nil, false, err
	}
	if len(s) <= maxText {
		return v, false, nil
	}
	end := maxText
	for end > 0 && !utf8.RuneStart(s[end]) {
		end--
	}
	short, err := json.Marshal(s[:end])
	return short, true, err
}

// parseRow reads one object, its members in order, without those that are null.
func parseRow(object []byte) (row, error) {
	dec := json.NewDecoder(bytes.NewReader(object))
	if t, err := dec.Token(); err != nil || t != json.Delim('{') {
		return nil, fmt.Errorf("a row is not an object: %w", err)
	}
	var r row
	for dec.More() {
		key, err := dec.Token()
		if err != nil {
			return nil, err
		}
		var value json.RawMessage
		if err := dec.Decode(&value); err != nil {
			return nil, err
		}
		if string(value) == "null" {
			continue
		}
		var tight bytes.Buffer
		if err := json.Compact(&tight, value); err != nil {
			return nil, err
		}
		name, _ := key.(string)
		r = append(r, field{name, tight.Bytes()})
	}
	return r, nil
}

// readJSON hands on each object of the array in path, one at a time: a table
// of an image can be larger than the memory.
func readJSON(path string, each func(row) error) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	dec := json.NewDecoder(bufio.NewReader(f))
	if t, err := dec.Token(); err != nil || t != json.Delim('[') {
		return errors.Join(errors.New("not an array"), err)
	}
	for dec.More() {
		var object json.RawMessage
		if err := dec.Decode(&object); err != nil {
			return err
		}
		r, err := parseRow(object)
		if err != nil {
			return err
		}
		if err := each(r); err != nil {
			return err
		}
	}
	_, err = dec.Token()
	return err
}

// readCSV hands on each row of path, without its empty cells.
func readCSV(path string, each func(row) error) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	in := csv.NewReader(bufio.NewReader(f))
	head, err := in.Read()
	if err != nil {
		return err
	}
	keys := append([]string(nil), head...)
	for {
		cells, err := in.Read()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		var r row
		for i, cell := range cells {
			if cell == "" {
				continue
			}
			value, err := cellValue(keys[i], cell)
			if err != nil {
				return err
			}
			r = append(r, field{keys[i], value})
		}
		if err := each(r); err != nil {
			return err
		}
	}
}

// cellValue undoes what slopmop does to a cell for the sake of a spreadsheet
// and a terminal: the apostrophe before what reads as a formula, and the
// quotes around text that is not printable.
func cellValue(key, cell string) (json.RawMessage, error) {
	if numbers[key] {
		if n, err := strconv.ParseInt(cell, 10, 64); err == nil {
			return strconv.AppendInt(nil, n, 10), nil
		}
	}
	if len(cell) > 1 && cell[0] == '\'' && strings.IndexByte("=+-@", cell[1]) >= 0 {
		cell = cell[1:]
	}
	if cell[0] == '"' {
		if plain, err := strconv.Unquote(cell); err == nil {
			cell = plain
		}
	}
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	err := enc.Encode(cell)
	return bytes.TrimSpace(b.Bytes()), err
}
