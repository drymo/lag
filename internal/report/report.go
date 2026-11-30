// Package report turns run records into per-command latency statistics.
package report

import (
	"encoding/json"
	"fmt"
	"io"
	"math"
	"sort"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/drymo/lag/internal/store"
)

// Row summarizes one tag or command over the current window.
type Row struct {
	Key       string   `json:"key"`
	N         int      `json:"runs"`
	P50       float64  `json:"p50_ms"`
	P95       float64  `json:"p95_ms"`
	PrevN     int      `json:"prev_runs"`
	DeltaPct  *float64 `json:"p50_change_pct"` // nil when there is no previous window
	WaitShare float64  `json:"wait_share"`     // fraction of wall time not spent on CPU
}

// Percentile returns the nearest-rank percentile (p in 0..100) of a sorted
// slice. An empty slice returns 0.
func Percentile(sorted []float64, p float64) float64 {
	n := len(sorted)
	if n == 0 {
		return 0
	}
	rank := int(math.Ceil(p / 100 * float64(n)))
	if rank < 1 {
		rank = 1
	}
	if rank > n {
		rank = n
	}
	return sorted[rank-1]
}

// ParseSince parses N followed by d (days), h (hours), or m (minutes).
func ParseSince(s string) (time.Duration, error) {
	if len(s) < 2 {
		return 0, fmt.Errorf("invalid duration %q (use 7d, 36h, or 90m)", s)
	}
	n, err := strconv.Atoi(s[:len(s)-1])
	if err != nil || n <= 0 {
		return 0, fmt.Errorf("invalid duration %q (use 7d, 36h, or 90m)", s)
	}
	switch s[len(s)-1] {
	case 'd':
		return time.Duration(n) * 24 * time.Hour, nil
	case 'h':
		return time.Duration(n) * time.Hour, nil
	case 'm':
		return time.Duration(n) * time.Minute, nil
	}
	return 0, fmt.Errorf("invalid duration %q (use 7d, 36h, or 90m)", s)
}

func key(r store.Record) string {
	if r.Tag != "" {
		return r.Tag
	}
	return strings.Join(r.Cmd, " ")
}

// Build summarizes the window ending at now and compares each key's p50 with
// the previous window of the same length. Rows are sorted by p95, largest
// first.
func Build(recs []store.Record, now time.Time, window time.Duration) []Row {
	cur := map[string][]store.Record{}
	prev := map[string][]store.Record{}
	for _, r := range recs {
		age := now.Sub(r.Time)
		switch {
		case age < 0:
			continue
		case age < window:
			cur[key(r)] = append(cur[key(r)], r)
		case age < 2*window:
			prev[key(r)] = append(prev[key(r)], r)
		}
	}

	rows := make([]Row, 0, len(cur))
	for k, rs := range cur {
		walls := make([]float64, len(rs))
		var wait float64
		for i, r := range rs {
			walls[i] = r.WallMs
			if r.WallMs > 0 {
				wait += clamp01((r.WallMs - r.UserMs - r.SysMs) / r.WallMs)
			}
		}
		sort.Float64s(walls)
		row := Row{
			Key:       k,
			N:         len(rs),
			P50:       Percentile(walls, 50),
			P95:       Percentile(walls, 95),
			PrevN:     len(prev[k]),
			WaitShare: wait / float64(len(rs)),
		}
		if pr := prev[k]; len(pr) > 0 {
			pw := make([]float64, len(pr))
			for i, r := range pr {
				pw[i] = r.WallMs
			}
			sort.Float64s(pw)
			if p50 := Percentile(pw, 50); p50 > 0 {
				d := (row.P50 - p50) / p50 * 100
				row.DeltaPct = &d
			}
		}
		rows = append(rows, row)
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].P95 != rows[j].P95 {
			return rows[i].P95 > rows[j].P95
		}
		return rows[i].Key < rows[j].Key
	})
	return rows
}

func clamp01(x float64) float64 {
	return math.Max(0, math.Min(1, x))
}

func fmtMs(ms float64) string {
	if ms >= 1000 {
		return fmt.Sprintf("%.2fs", ms/1000)
	}
	return fmt.Sprintf("%.0fms", ms)
}

// Options adjusts report output for sources without CPU data.
type Options struct {
	HideWait bool           // omit the WAIT column and wait_share field
	Prompted map[string]int // when non-nil, add a PROMPTED column and field
}

// withPrompted appends rows for keys that only have prompted calls.
func withPrompted(rows []Row, o Options) []Row {
	if o.Prompted == nil {
		return rows
	}
	seen := map[string]bool{}
	for _, r := range rows {
		seen[r.Key] = true
	}
	var extra []string
	for k, n := range o.Prompted {
		if n > 0 && !seen[k] {
			extra = append(extra, k)
		}
	}
	sort.Strings(extra)
	out := append([]Row(nil), rows...)
	for _, k := range extra {
		out = append(out, Row{Key: k})
	}
	return out
}

// WriteText prints rows as an aligned table.
func WriteText(w io.Writer, rows []Row) { WriteTextOpts(w, rows, Options{}) }

// WriteTextOpts prints rows as an aligned table, honoring o.
func WriteTextOpts(w io.Writer, rows []Row, o Options) {
	rows = withPrompted(rows, o)
	if len(rows) == 0 {
		fmt.Fprintln(w, "no runs recorded")
		return
	}
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	head := "KEY\tRUNS\tP50\tP95\tCHANGE"
	if !o.HideWait {
		head += "\tWAIT"
	}
	if o.Prompted != nil {
		head += "\tPROMPTED"
	}
	fmt.Fprintln(tw, head)
	for _, r := range rows {
		p50, p95, change := "n/a", "n/a", "n/a"
		if r.N > 0 {
			p50, p95 = fmtMs(r.P50), fmtMs(r.P95)
			if r.DeltaPct != nil {
				change = fmt.Sprintf("%+.0f%%", *r.DeltaPct)
			}
		}
		line := fmt.Sprintf("%s\t%d\t%s\t%s\t%s", r.Key, r.N, p50, p95, change)
		if !o.HideWait {
			line += fmt.Sprintf("\t%.0f%%", r.WaitShare*100)
		}
		if o.Prompted != nil {
			line += fmt.Sprintf("\t%d", o.Prompted[r.Key])
		}
		fmt.Fprintln(tw, line)
	}
	tw.Flush()
}

type jsonRow struct {
	Key       string   `json:"key"`
	N         int      `json:"runs"`
	P50       float64  `json:"p50_ms"`
	P95       float64  `json:"p95_ms"`
	PrevN     int      `json:"prev_runs"`
	DeltaPct  *float64 `json:"p50_change_pct"`
	WaitShare *float64 `json:"wait_share,omitempty"`
	Prompted  *int     `json:"prompted,omitempty"`
}

// WriteJSON prints rows as a JSON array.
func WriteJSON(w io.Writer, rows []Row) error { return WriteJSONOpts(w, rows, Options{}) }

// WriteJSONOpts prints rows as a JSON array, honoring o.
func WriteJSONOpts(w io.Writer, rows []Row, o Options) error {
	rows = withPrompted(rows, o)
	out := make([]jsonRow, 0, len(rows))
	for _, r := range rows {
		j := jsonRow{Key: r.Key, N: r.N, P50: r.P50, P95: r.P95, PrevN: r.PrevN, DeltaPct: r.DeltaPct}
		if !o.HideWait {
			ws := r.WaitShare
			j.WaitShare = &ws
		}
		if o.Prompted != nil {
			n := o.Prompted[r.Key]
			j.Prompted = &n
		}
		out = append(out, j)
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(out)
}
