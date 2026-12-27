package coindex

import (
	"os"
	"strconv"
	"strings"
	"testing"
)

// Compare each interval and correction count against the direct Python
// row-set solver. The original data are local and checked by digest.
func TestVotesAudit(t *testing.T) {
	if os.Getenv("FMATRIX_VOTES_AUDIT") != "1" {
		t.Skip("requires local row-groups-inputs")
	}
	num := func(s string) int {
		v, e := strconv.Atoi(s)
		if e != nil {
			t.Fatal(e)
		}
		return v
	}
	plans := map[[2]string]map[string]string{}
	for _, p := range panelRecords(t, "votes/plans.csv") {
		plans[[2]string{p["case"], p["method"]}] = p
	}
	cases := panelRecords(t, "votes/cases.csv")
	if len(plans) != 336 || len(cases) != 42 {
		t.Fatal("roster")
	}
	checked, corrections := 0, 0
	for _, c := range cases {
		name := c["case"]
		m, n := num(c["m"]), 0
		for _, x := range strings.Fields(c["active"]) {
			if num(x) > 0 {
				n++
			}
		}
		rows, cols := panelBytes(t, name, c["inputs"], m, n)
		packed := make([]byte, 16*m)
		var ids []byte
		for j, g := range cols {
			var active byte
			for i := range m {
				x := rows[i*n+j]
				packed[g*m+i] = x
				active |= x
			}
			for b := range 8 {
				if active>>b&1 != 0 {
					ids = append(ids, byte(8*g+b))
				}
			}
		}
		for id, label := range []string{"price", "single", "flat4", "right4", "left4", "both4", "lower", "upper"} {
			key := [2]string{name, label}
			p := plans[key]
			v, ok := PlanVotes(packed, m, ids, VoteMode(id))
			if !ok || len(ids) != num(p["n"]) || v.Count != num(p["groups"]) || v.Fee != num(p["fee"]) {
				t.Fatal(name, label, "cost", v, p)
			}
			at, fix := 0, 0
			for i, part := range v.Parts[:v.Count] {
				get := func(k string) int { return num(strings.Fields(p[k])[i]) }
				want := VotePart{Interval{at, at + get("widths"), get("sizes")}, get("tails"), get("adds") + get("subs")}
				if part != want {
					t.Fatal(name, label, i, part, want)
				}
				at = part.End
				fix += part.Errors
				checked++
			}
			if at != len(ids) || fix != v.Errors {
				t.Fatal("incomplete")
			}
			corrections += fix
			delete(plans, key)
		}
	}
	if len(plans) > 0 {
		t.Fatal("cover")
	}
	t.Log("selected intervals", checked, "corrected bits", corrections)
}
