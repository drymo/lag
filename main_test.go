package main

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/drymo/lag/internal/report"
	"github.com/drymo/lag/internal/store"
)

func TestReportSurvivesCorruptStoreLine(t *testing.T) {
	p := filepath.Join(t.TempDir(), "runs.jsonl")
	good := store.Record{Time: time.Now().Add(-time.Hour), Tag: "t", Cmd: []string{"x"}, WallMs: 100}
	if err := store.Append(p, good); err != nil {
		t.Fatal(err)
	}
	f, _ := os.OpenFile(p, os.O_APPEND|os.O_WRONLY, 0o644)
	f.WriteString("garbage\n")
	f.Close()
	if err := store.Append(p, good); err != nil {
		t.Fatal(err)
	}
	recs, err := store.Load(p)
	if err != nil {
		t.Fatal(err)
	}
	rows := report.Build(recs, time.Now(), 7*24*time.Hour)
	if len(rows) != 1 || rows[0].N != 2 {
		t.Fatalf("got %+v, want one row with 2 runs", rows)
	}
}

func TestFlagsAfterDoubleDashBelongToCommand(t *testing.T) {
	tag, cmd, err := parseRunArgs([]string{"--", "ls", "-t", "x"})
	if err != nil {
		t.Fatal(err)
	}
	if tag != "" || !reflect.DeepEqual(cmd, []string{"ls", "-t", "x"}) {
		t.Fatalf("got tag %q cmd %v", tag, cmd)
	}
}

func TestParseRunArgsTag(t *testing.T) {
	tag, cmd, err := parseRunArgs([]string{"-t", "build", "--", "go", "build"})
	if err != nil {
		t.Fatal(err)
	}
	if tag != "build" || !reflect.DeepEqual(cmd, []string{"go", "build"}) {
		t.Fatalf("got tag %q cmd %v", tag, cmd)
	}
}

func TestParseRunArgsRequiresCommand(t *testing.T) {
	if _, _, err := parseRunArgs([]string{"-t", "x", "--"}); err == nil {
		t.Fatal("want error for empty command")
	}
	if _, _, err := parseRunArgs([]string{"-t", "x"}); err == nil {
		t.Fatal("want error for missing --")
	}
}
