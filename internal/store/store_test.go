package store

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func rec(tag string, wall float64) Record {
	return Record{
		Time:   time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC),
		Tag:    tag,
		Cmd:    []string{"go", "test"},
		Exit:   0,
		WallMs: wall,
		UserMs: 10,
		SysMs:  5,
	}
}

func TestAppendThenLoadRoundTrips(t *testing.T) {
	p := filepath.Join(t.TempDir(), "sub", "runs.jsonl")
	a, b := rec("a", 100), rec("", 200)
	if err := Append(p, a); err != nil {
		t.Fatal(err)
	}
	if err := Append(p, b); err != nil {
		t.Fatal(err)
	}
	got, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	want := []Record{a, b}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestLoadMissingFileReturnsNil(t *testing.T) {
	got, err := Load(filepath.Join(t.TempDir(), "nope.jsonl"))
	if err != nil || got != nil {
		t.Fatalf("got %v, %v; want nil, nil", got, err)
	}
}

func TestLoadSkipsCorruptLines(t *testing.T) {
	p := filepath.Join(t.TempDir(), "runs.jsonl")
	if err := Append(p, rec("a", 1)); err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(p, os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	f.WriteString("not json\n{\"time\":\"2026-11-28T12:00:00Z\",\"cmd\":[\"x\"\n")
	f.Close()
	if err := Append(p, rec("b", 2)); err != nil {
		t.Fatal(err)
	}
	got, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Tag != "a" || got[1].Tag != "b" {
		t.Fatalf("got %+v, want 2 valid records a, b", got)
	}
}

func TestPathHonoursLagFile(t *testing.T) {
	t.Setenv("LAG_FILE", "/tmp/custom.jsonl")
	if got := Path(); got != "/tmp/custom.jsonl" {
		t.Fatalf("got %q", got)
	}
}

func TestLoadSurvivesVeryLongLine(t *testing.T) {
	p := filepath.Join(t.TempDir(), "runs.jsonl")
	if err := Append(p, rec("a", 1)); err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(p, os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	f.WriteString(strings.Repeat("x", 1_100_000) + "\n")
	f.Close()
	if err := Append(p, rec("b", 2)); err != nil {
		t.Fatal(err)
	}
	got, err := Load(p)
	if err != nil {
		t.Fatalf("Load failed on a long line: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("got %d records, want 2", len(got))
	}
}

func TestAppendAfterUnterminatedLineKeepsNewRecord(t *testing.T) {
	p := filepath.Join(t.TempDir(), "runs.jsonl")
	if err := os.WriteFile(p, []byte(`{"time":"2026-11-28T12:00:00Z","exi`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Append(p, rec("new", 7)); err != nil {
		t.Fatal(err)
	}
	got, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Tag != "new" {
		t.Fatalf("got %+v, want exactly the new record", got)
	}
}
