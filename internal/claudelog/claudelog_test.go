package claudelog

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var base = time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)

func ts(off float64) string {
	return base.Add(time.Duration(off * float64(time.Second))).Format(time.RFC3339Nano)
}

func use(off float64, blocks ...string) string {
	return fmt.Sprintf(`{"type":"assistant","timestamp":%q,"message":{"content":[%s]}}`, ts(off), strings.Join(blocks, ","))
}

func block(id, name, command string) string {
	if command == "" {
		return fmt.Sprintf(`{"type":"tool_use","id":%q,"name":%q,"input":{"file_path":"x"}}`, id, name)
	}
	return fmt.Sprintf(`{"type":"tool_use","id":%q,"name":%q,"input":{"command":%q}}`, id, name, command)
}

func result(off float64, perm string, ids ...string) string {
	var bs []string
	for _, id := range ids {
		bs = append(bs, fmt.Sprintf(`{"type":"tool_result","tool_use_id":%q,"content":"secret output"}`, id))
	}
	p := ""
	if perm != "" {
		p = `,"permissionDecision":` + perm
	}
	return fmt.Sprintf(`{"type":"user","timestamp":%q,"message":{"content":[%s]}%s}`, ts(off), strings.Join(bs, ","), p)
}

func writeLog(t *testing.T, lines ...string) string {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, "proj")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "s.jsonl"), []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

func TestLoadPairsByIDAndComputesDuration(t *testing.T) {
	root := writeLog(t, use(0, block("a", "Bash", "go test ./...")), result(4.5, "", "a"))
	calls, err := Load(root, time.Time{})
	if err != nil || len(calls) != 1 {
		t.Fatalf("calls=%v err=%v", calls, err)
	}
	c := calls[0]
	if c.DurMs != 4500 || c.Tool != "Bash" || c.Cmd != "go" {
		t.Fatalf("got %+v", c)
	}
}

func TestLoadParallelCallsGetOwnDurations(t *testing.T) {
	root := writeLog(t,
		use(0, block("a", "Bash", "git status"), block("b", "Bash", "go build")),
		result(1, "", "a"), result(6, "", "b"))
	calls, _ := Load(root, time.Time{})
	got := map[string]float64{}
	for _, c := range calls {
		got[c.Cmd] = c.DurMs
	}
	if len(calls) != 2 || got["git"] != 1000 || got["go"] != 6000 {
		t.Fatalf("got %v", got)
	}
}

func TestLoadSkipsUnpairedMissingTimestampMalformedAndNegative(t *testing.T) {
	root := writeLog(t,
		use(0, block("unpaired", "Bash", "go test")),
		`{"type":"assistant","message":{"content":[`+block("nots", "Bash", "go")+`]}}`,
		result(1, "", "nots"),
		`{not json`,
		use(10, block("neg", "Bash", "go")), result(5, "", "neg"),
		use(20, block("good", "Bash", "go")), result(22, "", "good"))
	calls, _ := Load(root, time.Time{})
	if len(calls) != 1 || calls[0].DurMs != 2000 {
		t.Fatalf("got %+v", calls)
	}
}

func TestLoadExcludesAskUserQuestion(t *testing.T) {
	root := writeLog(t, use(0, block("a", "AskUserQuestion", "")), result(70, "", "a"))
	calls, _ := Load(root, time.Time{})
	if len(calls) != 0 {
		t.Fatalf("got %+v", calls)
	}
}

func TestLoadExcludesRejectedAndMarksPrompted(t *testing.T) {
	root := writeLog(t,
		use(0, block("r", "Bash", "rm")), result(1, `{"decision":"reject","source":"config"}`, "r"),
		use(10, block("u", "Bash", "go")), result(12, `{"decision":"accept","source":"user_temporary"}`, "u"),
		use(20, block("c", "Bash", "git")), result(21, `{"decision":"accept","source":"config"}`, "c"))
	calls, _ := Load(root, time.Time{})
	if len(calls) != 2 {
		t.Fatalf("got %+v", calls)
	}
	for _, c := range calls {
		if c.Cmd == "go" && !c.Prompted || c.Cmd == "git" && c.Prompted {
			t.Fatalf("wrong prompted flag: %+v", c)
		}
	}
}

func TestLoadFiltersByCallTimeNotFileTime(t *testing.T) {
	old := `{"type":"assistant","timestamp":"2026-01-01T00:00:00Z","message":{"content":[` + block("o", "Bash", "go") + `]}}`
	oldr := `{"type":"user","timestamp":"2026-01-01T00:00:02Z","message":{"content":[{"type":"tool_result","tool_use_id":"o"}]}}`
	root := writeLog(t, old, oldr, use(0, block("n", "Bash", "go")), result(1, "", "n"))
	calls, _ := Load(root, time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC))
	if len(calls) != 1 || !calls[0].Time.Equal(base) {
		t.Fatalf("got %+v", calls)
	}
}

func TestLoadSurvivesVeryLongLine(t *testing.T) {
	long := `{"type":"x","pad":"` + strings.Repeat("a", 1_100_000) + `"}`
	root := writeLog(t,
		use(0, block("a", "Bash", "go")), result(1, "", "a"),
		long,
		use(10, block("b", "Bash", "go")), result(12, "", "b"))
	calls, _ := Load(root, time.Time{})
	if len(calls) != 2 {
		t.Fatalf("got %d calls", len(calls))
	}
}

func TestLoadMissingRootReturnsNil(t *testing.T) {
	calls, err := Load(filepath.Join(t.TempDir(), "nope"), time.Time{})
	if calls != nil || err != nil {
		t.Fatalf("got %v %v", calls, err)
	}
}

func TestCallDoesNotRetainArguments(t *testing.T) {
	root := writeLog(t, use(0, block("a", "Bash", "go test --secret-arg-xyz")), result(1, "", "a"))
	calls, _ := Load(root, time.Time{})
	if s := fmt.Sprintf("%+v", calls[0]); strings.Contains(s, "secret-arg-xyz") || strings.Contains(s, "secret output") {
		t.Fatalf("leaked: %s", s)
	}
}

func TestFirstWord(t *testing.T) {
	cases := map[string]string{
		"go test ./...":              "go",
		`cd C:\p && go test`:         "go",
		"Set-Location x; go build":   "go",
		"Set-Location x && go build": "go",
		"cd /a/b; git log":           "git",
		"FOO=1 make":                 "make",
		"":                           "",
	}
	for in, want := range cases {
		if got := FirstWord(in); got != want {
			t.Errorf("FirstWord(%q) = %q, want %q", in, got, want)
		}
	}
}
