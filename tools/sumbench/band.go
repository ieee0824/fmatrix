package main

import (
	"encoding/csv"
	"fmt"
	"math/bits"
	"os"

	"fmatrix/factorgrid"
)

func sparseTerms(d sample) []factorgrid.MergeTerm {
	var nz []factorgrid.MergeTerm
	for j, v := range d.a {
		if v != 0 {
			nz = append(nz, factorgrid.MergeTerm{Row: j / d.k, Col: j % d.k, Value: int64(v)})
		}
	}
	return nz
}

// Compare bounds and reconstructed costs at increasing widths.
func bandCounts(data []sample) {
	w := csv.NewWriter(os.Stdout)
	record(w, "case", "group", "m", "k", "nnz", "active", "request", "width", "exact", "mandatory", "lower", "upper", "low_tree", "high_tree", "sum_tree", "balanced", "blocks", "adds", "muls", "retained_B", "work_B")
	for _, d := range data {
		nz := sparseTerms(d)
		best := mergePlan(d, "tree")
		qs := []batch{queries(d, 1), queries(d, 4)}
		lo, hi := 0, len(nz)
		for _, width := range []int{2, 4, 8, 16, 32} {
			p, z, err := factorgrid.CompileMergeBand(nz, d.m, d.k, width, factorgrid.MergeSearchOptions{Gates: 2 * len(d.a)})
			die(err)
			v := p.Stats()
			for _, q := range qs {
				q.method("band", plan{mul: p.Mul, fixed: true, words: p.WorkLen()})
			}
			check(v.Multiplies == best.muls && z.Mandatory <= z.Lower && lo <= z.Lower && z.Lower <= best.adds && best.adds <= v.Additions && v.Additions <= z.Upper && z.Upper <= hi, d.name+" bounds")
			lo, hi = z.Lower, z.Upper
			s := z.Costs
			check(v.Additions == min(s[0], s[1], s[2], s[3], s[4]) && s[1] <= z.Upper, d.name+" tree cost")
			blocks := max(1, (z.Active+z.Width)/(z.Width+1))
			check(s[4] <= (1+bits.Len(uint(blocks-1)))*best.adds, d.name+" blocks")
			record(w, d.name, d.group, d.m, d.k, len(nz), z.Active, width, z.Width, best.adds, z.Mandatory, z.Lower, z.Upper, s[0], s[1], s[2], s[3], s[4], v.Additions, v.Multiplies, p.RetainedBytes(), 8*p.WorkLen())
		}
		w.Flush()
		die(w.Error())
		fmt.Fprintln(os.Stderr, "verified bands", d.name)
	}
}
