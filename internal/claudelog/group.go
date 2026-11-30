package claudelog

import "github.com/drymo/lag/internal/store"

// Group turns calls into records keyed by tool (by "tool") or by tool plus
// first command word (by "cmd"). Hand-approved calls don't become records,
// because the wait includes human time; they are counted in prompted.
func Group(calls []Call, by string) (recs []store.Record, prompted map[string]int) {
	prompted = map[string]int{}
	for _, c := range calls {
		key := c.Tool
		if by == "cmd" && c.Cmd != "" {
			key = c.Tool + " " + c.Cmd
		}
		if c.Prompted {
			prompted[key]++
			continue
		}
		recs = append(recs, store.Record{Time: c.Time, Tag: key, Cmd: []string{key}, WallMs: c.DurMs})
	}
	return recs, prompted
}
