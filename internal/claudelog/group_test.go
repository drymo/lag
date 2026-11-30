package claudelog

import "testing"

var sample = []Call{
	{Tool: "Bash", Cmd: "go", DurMs: 100},
	{Tool: "Bash", Cmd: "git", DurMs: 200},
	{Tool: "Edit", DurMs: 5},
	{Tool: "Bash", Cmd: "go", DurMs: 300, Prompted: true},
}

func keys(recs []string) map[string]int {
	m := map[string]int{}
	for _, k := range recs {
		m[k]++
	}
	return m
}

func TestGroupByTool(t *testing.T) {
	recs, _ := Group(sample, "tool")
	var ks []string
	for _, r := range recs {
		ks = append(ks, r.Tag)
	}
	m := keys(ks)
	if m["Bash"] != 2 || m["Edit"] != 1 || len(recs) != 3 {
		t.Fatalf("got %v", m)
	}
}

func TestGroupByCmd(t *testing.T) {
	recs, _ := Group(sample, "cmd")
	var ks []string
	for _, r := range recs {
		ks = append(ks, r.Tag)
	}
	m := keys(ks)
	if m["Bash go"] != 1 || m["Bash git"] != 1 || m["Edit"] != 1 {
		t.Fatalf("got %v", m)
	}
}

func TestGroupCountsPromptedSeparately(t *testing.T) {
	recs, prompted := Group(sample, "cmd")
	if prompted["Bash go"] != 1 || len(recs) != 3 {
		t.Fatalf("prompted=%v recs=%d", prompted, len(recs))
	}
	for _, r := range recs {
		if r.Tag == "Bash go" && r.WallMs != 100 {
			t.Fatalf("prompted call leaked into stats: %+v", r)
		}
	}
}
