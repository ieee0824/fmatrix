package main

import (
	"fmt"
	"os"

	"fmatrix/internal/matrixcases"
	"fmatrix/orbit"
)

func hidden(w *writer) {
	w.row("size", "changes", "groups", "span", "series", "complete", "found", "true_pairs", "found_pairs", "overlap",
		"matched", "one", "given", "discovered", "plan_B", "work_B", "verified")
	checked := 0
	for _, d := range []int{64, 128, 256, 512} {
		for _, g := range []int{1, 2, 4, 8, 16} {
			if g != 4 && d != 128 && d != 512 {
				continue
			}
			levels := []int{3}
			if g == 4 {
				levels = []int{0, 1, 3, 8, 16, d}
			}
			for _, edits := range levels {
				for _, span := range []int{101, 8*(d+1) + 1} {
					for s := uint64(53201); s <= 53220; s++ {
						a := matrixcases.WalkSeries(d, d, g, edits, true, s, span)
						blind(w, a, g, edits, span, s)
						checked++
					}
					fmt.Fprintln(os.Stderr, checked, "/", 1280, d, g, edits, span)
					w.flush()
				}
			}
		}
	}
	if checked != 1280 {
		panic("bad case count")
	}
}

func blind(w *writer, a matrixcases.Matrix, groups, edits, span int, seed uint64) {
	d := a.M
	discovered, ok, err := orbit.Discover(a.A, d, d, false, groupLimit)
	must(err)
	i, j, both := overlap(d, a.Labels, discovered.Labels)
	v := verify(a)
	_, one := v.plan(1, nil, orbit.Refit)
	_, given := v.plan(groups, canonical(a.Labels, groups), orbit.Refit)
	p, price := v.plan(discovered.Groups, discovered.Labels, orbit.Refit)
	matched := i == both && j == both
	if (!ok || discovered.Groups == 1) && price != one {
		panic("incorrect fallback")
	}
	if matched && (groups != discovered.Groups || price != given) {
		panic("inconsistent partition")
	}
	w.row(d, edits, groups, span, seed, ok, discovered.Groups, i, j, both, matched, one, given, price,
		p.RetainedBytes(), 8*p.WorkLen(1), 15*d)
}

// Random pivot selection orders the extra zero rows by group ID.
// Number groups by first physical row to couple the two searches.
func canonical(lab []int, groups int) []int {
	if groups == 1 {
		return nil
	}
	ids := make([]int, groups)
	next := 0
	out := make([]int, len(lab))
	for j, g := range lab {
		if ids[g] == 0 {
			next++
			ids[g] = next
		}
		out[j] = ids[g] - 1
	}
	if next != groups {
		panic("missing label")
	}
	return out
}
