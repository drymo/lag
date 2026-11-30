package report

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/drymo/lag/internal/store"
)

var now = time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)

func at(daysAgo float64, tag string, cmd []string, wall, user, sys float64) store.Record {
	return store.Record{
		Time:   now.Add(-time.Duration(daysAgo * 24 * float64(time.Hour))),
		Tag:    tag,
		Cmd:    cmd,
		WallMs: wall,
		UserMs: user,
		SysMs:  sys,
	}
}

func TestPercentileNearestRank(t *testing.T) {
	s := []float64{1, 2, 3, 4, 5, 6, 7, 8, 9, 10}
	if got := Percentile(s, 50); got != 5 {
		t.Fatalf("p50 = %v, want 5", got)
	}
	if got := Percentile(s, 95); got != 10 {
		t.Fatalf("p95 = %v, want 10", got)
	}
}

func TestPercentileSingleSample(t *testing.T) {
	for _, p := range []float64{0, 50, 95, 100} {
		if got := Percentile([]float64{42}, p); got != 42 {
			t.Fatalf("p%v = %v, want 42", p, got)
		}
	}
	if got := Percentile(nil, 50); got != 0 {
		t.Fatalf("empty = %v, want 0", got)
	}
}

func TestBuildGroupsByTagThenCommand(t *testing.T) {
	recs := []store.Record{
		at(1, "build", []string{"go", "build"}, 100, 0, 0),
		at(1, "build", []string{"make"}, 300, 0, 0),
		at(1, "", []string{"npm", "test"}, 200, 0, 0),
	}
	rows := Build(recs, now, 7*24*time.Hour)
	if len(rows) != 2 {
		t.Fatalf("got %d rows, want 2: %+v", len(rows), rows)
	}
	if rows[0].Key != "build" || rows[0].N != 2 {
		t.Fatalf("row0 = %+v, want key build n 2 (largest p95 first)", rows[0])
	}
	if rows[1].Key != "npm test" {
		t.Fatalf("row1 key = %q, want %q", rows[1].Key, "npm test")
	}
}

func TestBuildDeltaAgainstPreviousWindow(t *testing.T) {
	recs := []store.Record{
		at(10, "t", []string{"x"}, 100, 0, 0),
		at(2, "t", []string{"x"}, 150, 0, 0),
	}
	rows := Build(recs, now, 7*24*time.Hour)
	if len(rows) != 1 || rows[0].DeltaPct == nil {
		t.Fatalf("want one row with a delta, got %+v", rows)
	}
	if got := *rows[0].DeltaPct; got != 50 {
		t.Fatalf("delta = %v, want 50", got)
	}
	if rows[0].PrevN != 1 || rows[0].N != 1 {
		t.Fatalf("n/prevN = %d/%d, want 1/1", rows[0].N, rows[0].PrevN)
	}
}

func TestBuildNoPreviousWindowHasNilDelta(t *testing.T) {
	rows := Build([]store.Record{at(1, "t", []string{"x"}, 100, 0, 0)}, now, 7*24*time.Hour)
	if len(rows) != 1 || rows[0].DeltaPct != nil {
		t.Fatalf("want nil delta, got %+v", rows)
	}
}

func TestBuildClampsWaitShare(t *testing.T) {
	// CPU time above wall time (multi-core child) must not go negative.
	rows := Build([]store.Record{at(1, "t", []string{"x"}, 100, 300, 50)}, now, 7*24*time.Hour)
	if got := rows[0].WaitShare; got != 0 {
		t.Fatalf("wait share = %v, want 0", got)
	}
	// Mostly waiting: 100 ms wall, 20 ms CPU.
	rows = Build([]store.Record{at(1, "t", []string{"x"}, 100, 15, 5)}, now, 7*24*time.Hour)
	if got := rows[0].WaitShare; got < 0.79 || got > 0.81 {
		t.Fatalf("wait share = %v, want 0.8", got)
	}
}

func TestParseSince(t *testing.T) {
	cases := map[string]time.Duration{
		"7d":  7 * 24 * time.Hour,
		"36h": 36 * time.Hour,
		"90m": 90 * time.Minute,
	}
	for in, want := range cases {
		got, err := ParseSince(in)
		if err != nil || got != want {
			t.Fatalf("ParseSince(%q) = %v, %v; want %v", in, got, err, want)
		}
	}
	for _, bad := range []string{"abc", "", "0d", "-1d", "7"} {
		if _, err := ParseSince(bad); err == nil {
			t.Fatalf("ParseSince(%q) should fail", bad)
		}
	}
}

func TestWriteTextEmptyPrintsNoRuns(t *testing.T) {
	var b bytes.Buffer
	WriteText(&b, nil)
	if got := strings.TrimSpace(b.String()); got != "no runs recorded" {
		t.Fatalf("got %q", got)
	}
}

func TestWriteTextShowsNAWithoutPreviousWindow(t *testing.T) {
	rows := Build([]store.Record{at(1, "t", []string{"x"}, 100, 0, 0)}, now, 7*24*time.Hour)
	var b bytes.Buffer
	WriteText(&b, rows)
	out := b.String()
	if !strings.Contains(out, "n/a") || strings.Contains(out, "NaN") {
		t.Fatalf("want n/a and no NaN:\n%s", out)
	}
}

func TestWriteJSONEmptyIsArray(t *testing.T) {
	var b bytes.Buffer
	if err := WriteJSON(&b, nil); err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(b.String()); got != "[]" {
		t.Fatalf("got %q, want []", got)
	}
}

func TestWriteTextHideWaitOmitsColumn(t *testing.T) {
	rows := Build([]store.Record{at(1, "t", []string{"x"}, 100, 0, 0)}, now, 7*24*time.Hour)
	var b bytes.Buffer
	WriteTextOpts(&b, rows, Options{HideWait: true})
	if strings.Contains(b.String(), "WAIT") {
		t.Fatalf("WAIT shown:\n%s", b.String())
	}
}

func TestWriteTextShowsPromptedColumn(t *testing.T) {
	rows := Build([]store.Record{at(1, "a", []string{"a"}, 100, 0, 0)}, now, 7*24*time.Hour)
	var b bytes.Buffer
	WriteTextOpts(&b, rows, Options{HideWait: true, Prompted: map[string]int{"a": 2, "only": 3}})
	out := b.String()
	if !strings.Contains(out, "PROMPTED") || !strings.Contains(out, "only") || !strings.Contains(out, "n/a") {
		t.Fatalf("missing prompted data:\n%s", out)
	}
}

func TestWriteJSONOptsOmitsWaitShare(t *testing.T) {
	rows := Build([]store.Record{at(1, "a", []string{"a"}, 100, 0, 0)}, now, 7*24*time.Hour)
	var b bytes.Buffer
	if err := WriteJSONOpts(&b, rows, Options{HideWait: true, Prompted: map[string]int{"a": 1}}); err != nil {
		t.Fatal(err)
	}
	out := b.String()
	if strings.Contains(out, "wait_share") || !strings.Contains(out, `"prompted": 1`) {
		t.Fatalf("got:\n%s", out)
	}
}

func TestWriteTextUnchangedWithZeroOptions(t *testing.T) {
	rows := Build([]store.Record{at(1, "a", []string{"a"}, 100, 20, 10)}, now, 7*24*time.Hour)
	var a, b bytes.Buffer
	WriteText(&a, rows)
	WriteTextOpts(&b, rows, Options{})
	want := "KEY  RUNS  P50    P95    CHANGE  WAIT\na    1     100ms  100ms  n/a     70%\n"
	if a.String() != want || b.String() != want {
		t.Fatalf("got %q / %q", a.String(), b.String())
	}
}
