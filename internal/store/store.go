// Package store reads and writes lag's run records as JSON Lines.
package store

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

// Record is one timed run of a command.
type Record struct {
	Time   time.Time `json:"time"`
	Tag    string    `json:"tag,omitempty"`
	Cmd    []string  `json:"cmd"`
	Exit   int       `json:"exit"`
	WallMs float64   `json:"wall_ms"`
	UserMs float64   `json:"user_ms"`
	SysMs  float64   `json:"sys_ms"`
}

// Path returns LAG_FILE if set, else <user config dir>/lag/runs.jsonl.
func Path() string {
	if p := os.Getenv("LAG_FILE"); p != "" {
		return p
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		dir = "."
	}
	return filepath.Join(dir, "lag", "runs.jsonl")
}

// Append writes r as one JSON line, creating parent directories as needed.
// It issues a single write so concurrent appends don't interleave.
func Append(path string, r Record) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	b, err := json.Marshal(r)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return err
	}
	line := append(b, '\n')
	if !endsWithNewline(f) {
		// A crashed write left a partial line; end it so this record stands alone.
		line = append([]byte{'\n'}, line...)
	}
	if _, err := f.Write(line); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// Load returns every parseable record in order. A missing file yields
// nil, nil. Lines that don't parse are skipped.
func Load(path string) ([]Record, error) {
	f, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var out []Record
	br := bufio.NewReader(f)
	for {
		line, err := br.ReadBytes('\n')
		var r Record
		if len(line) > 0 && json.Unmarshal(line, &r) == nil {
			out = append(out, r)
		}
		if err == io.EOF {
			return out, nil
		}
		if err != nil {
			return out, err
		}
	}
}

// endsWithNewline reports whether f is empty or its last byte is '\n'.
func endsWithNewline(f *os.File) bool {
	st, err := f.Stat()
	if err != nil || st.Size() == 0 {
		return true
	}
	var b [1]byte
	if _, err := f.ReadAt(b[:], st.Size()-1); err != nil {
		return true
	}
	return b[0] == '\n'
}
