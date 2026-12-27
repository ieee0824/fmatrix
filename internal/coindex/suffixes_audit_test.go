package coindex

import (
	"os"
	"strconv"
	"strings"
	"testing"
)

// The archive has support counts and input digests, but no raw public
// inputs. With the local fixtures verify the whole support profile, not
// just the final dictionary sizes, bandwidth and answers.
func TestSuffixesAudit(t *testing.T) {
	if os.Getenv("FMATRIX_SUFFIX_AUDIT") != "1" {
		t.Skip("requires local row-groups-inputs")
	}
	num := func(s string) int {
		v, e := strconv.Atoi(s)
		if e != nil {
			t.Fatal(e)
		}
		return v
	}
	cases := map[string]map[string]string{}
	for _, r := range panelRecords(t, "suffixes/cases.csv") {
		cases[r["case"]] = r
	}
	plans := map[[2]string]map[string]string{}
	for _, p := range panelRecords(t, "suffixes/plans.csv") {
		plans[[2]string{p["case"], p["method"]}] = p
	}
	supports := panelRecords(t, "suffixes/support.csv")
	if len(cases) != 30 || len(plans) != 120 || len(supports) != 60 {
		t.Fatal("roster")
	}
	checked, total := 0, 0
	for _, r := range supports {
		name := r["case"]
		c := cases[name]
		m, n := num(c["m"]), 0
		for _, x := range strings.Fields(c["active"]) {
			if num(x) > 0 {
				n++
			}
		}
		rows, cols := panelBytes(t, name, c["inputs"], m, n)
		packed := make([]byte, 16*m)
		for j, g := range cols {
			for i := range m {
				packed[g*m+i] = rows[i*n+j]
			}
		}
		var ids []byte
		for _, x := range strings.Fields(r["ids"]) {
			ids = append(ids, byte(num(x)))
		}
		var want [129][129]uint16
		var width [129]int
		for start, list := range strings.Split(r["support"], "|") {
			for j, q := range strings.Fields(list) {
				end := start + 1 + j
				want[end][j+1] = uint16(num(q))
				width[end] = max(width[end], j+1)
				total++
			}
		}
		var support [129]uint16
		s := suffixIndex{rank: make([]byte, m), classes: 1}
		prev := ids[0]
		for i, g := range ids {
			s.extend(packed[int(prev/8)*m:], packed[int(g/8)*m:], prev&7, g&7, &support)
			if s.width != width[i+1] {
				t.Fatal(name, i, "width")
			}
			for w := 1; w <= s.width; w++ {
				if support[w] != want[i+1][w] {
					t.Fatal(name, i, w, "count")
				}
				checked++
			}
			prev = g
		}
		labels := []string{"edge8", "edge1"}
		if r["source"] == "live" {
			labels = []string{"live", "long"}
		}
		for _, label := range labels {
			key := [2]string{name, label}
			p := plans[key]
			step := 1
			if label == "edge8" {
				step = 8
			}
			v, ok := PlanSuffixes(packed, m, ids, step, label == "long")
			if !ok || v.Count != num(p["parts"]) || v.Fee != num(p["fee"]) {
				t.Fatal(name, label, "cost")
			}
			widths, sizes := strings.Fields(p["widths"]), strings.Fields(p["sizes"])
			for i, part := range v.Parts[:v.Count] {
				if part.End-part.Start != num(widths[i]) || part.Q != num(sizes[i]) {
					t.Fatal(name, label, i, "segment")
				}
			}
			delete(plans, key)
		}
	}
	if checked != total || len(plans) != 0 {
		t.Fatal("incomplete profiles")
	}
	t.Log("intervals", total, "partitions", 2*len(supports))
}
