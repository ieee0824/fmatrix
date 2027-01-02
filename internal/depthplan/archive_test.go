package depthplan

import (
	"encoding/csv"
	"os"
	"strconv"
	"testing"
)

// Reconstruct the schedules behind the table. Matching the lengths
// alone would not catch a broken traceback, a repeated input tile or a
// live panel overlapping an output row.
func TestArchivedFrontierVisits(t *testing.T) {
	if os.Getenv("FMATRIX_CHECK_FRONTIER") != "1" {
		t.Skip("set FMATRIX_CHECK_FRONTIER=1 to check the full shape grid")
	}
	f, err := os.Open("../../results/simulcheck/column-frontier.csv")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	rows, err := csv.NewReader(f).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 721 {
		t.Fatal("unexpected record count", len(rows))
	}
	index := make(map[string]int)
	for i, name := range rows[0] {
		index[name] = i
	}
	seen := make(map[Shape]bool)
	var calls int
	for _, row := range rows[1:] {
		field := func(name string) int {
			i, ok := index[name]
			if !ok {
				t.Fatal("missing column", name)
			}
			n, err := strconv.Atoi(row[i])
			if err != nil {
				t.Fatal(err)
			}
			return n
		}
		s := Shape{field("rows"), field("cols"), field("k"), int64(field("words"))}
		if seen[s] {
			t.Fatal("duplicate shape", s)
		}
		seen[s] = true
		verify := func(name string, plan []Visit) {
			if len(plan) != field(name) {
				t.Fatal(s, name, len(plan), field(name))
			}
			checkVisits(t, s, plan)
			calls += len(plan)
		}
		verify("corner", s.Corner(field("whole")))
		verify("frontier", s.Frontier(field("corner")))
		verify("staircase", s.Staircase(max(1, s.ExpansionBound().WideAt)))
	}
	t.Logf("checked %d calls in three schedules on %d shapes", calls, len(seen))
}
