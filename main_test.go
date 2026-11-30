package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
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

func TestClaudeCmdEmptyDirPrintsNotFound(t *testing.T) {
	var b bytes.Buffer
	code := claudeCmd([]string{"--dir", filepath.Join(t.TempDir(), "none")}, &b)
	if code != 0 || !strings.Contains(b.String(), "no Claude Code logs found at") {
		t.Fatalf("code=%d out=%q", code, b.String())
	}
}

func TestClaudeCmdRejectsBadBy(t *testing.T) {
	var b bytes.Buffer
	if code := claudeCmd([]string{"--by", "nope", "--dir", t.TempDir()}, &b); code != 2 {
		t.Fatalf("code=%d", code)
	}
}

func TestClaudeCmdEndToEnd(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "proj")
	os.MkdirAll(dir, 0o755)
	t0 := time.Now().Add(-time.Hour).UTC()
	use := fmt.Sprintf(`{"type":"assistant","timestamp":%q,"message":{"content":[{"type":"tool_use","id":"a","name":"Bash","input":{"command":"go test --secret-arg-xyz"}}]}}`, t0.Format(time.RFC3339Nano))
	res := fmt.Sprintf(`{"type":"user","timestamp":%q,"message":{"content":[{"type":"tool_result","tool_use_id":"a"}]}}`, t0.Add(3*time.Second).Format(time.RFC3339Nano))
	os.WriteFile(filepath.Join(dir, "s.jsonl"), []byte(use+"\n"+res+"\n"), 0o644)
	var b bytes.Buffer
	if code := claudeCmd([]string{"--dir", root}, &b); code != 0 {
		t.Fatalf("code=%d", code)
	}
	out := b.String()
	if !strings.Contains(out, "Bash") || strings.Contains(out, "WAIT") || strings.Contains(out, "secret-arg-xyz") {
		t.Fatalf("bad output:\n%s", out)
	}
}

func TestClaudeCmdExistingEmptyDirPrintsNotFound(t *testing.T) {
	var b bytes.Buffer
	code := claudeCmd([]string{"--dir", t.TempDir()}, &b)
	if code != 0 || !strings.Contains(b.String(), "no Claude Code logs found at") {
		t.Fatalf("code=%d out=%q", code, b.String())
	}
}
