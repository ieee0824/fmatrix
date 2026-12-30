package main

import (
	"fmt"
	"os"
	"slices"

	"fmatrix/internal/matrixcases"
	"fmatrix/orbit"
)

func matrices(w *writer, cases []matrixcases.Spec, only string) {
	w.row("case", "rows", "cols", "complete", "found", "one", "found_refit", "found_B", "best_of_two", "deep",
		"found_exact", "plain_sign", "edge_lb", "group_lb", "group_ub", "groups",
		"greedy_fixed_lb", "greedy_fixed_ub", "greedy_retree", "greedy_groups",
		"row_lb", "link_lb", "mark_lb", "weighted_lb", "size_basic", "size_root", "size_lb", "joint_lb", "combined_lb", "combined_ub", "proved", "verified")
	done := 0
	for _, s := range cases {
		if only != "" && s.Name != only {
			continue
		}
		a, e := s.Load()
		must(e)
		coverMatrix(w, a)
		done++
		w.flush()
		fmt.Fprintln(os.Stderr, done, "/", len(cases), s.Name)
	}
	if done == 0 {
		panic("no matching inputs")
	}
}

func coverMatrix(w *writer, a matrixcases.Matrix) {
	m, n := a.M, a.K
	v := verify(a)
	guess, ok, e := orbit.Discover(a.A, m, n, false, groupLimit)
	must(e)
	_, one := v.plan(1, nil, orbit.Refit)
	p, found := v.plan(guess.Groups, guess.Labels, orbit.Refit)
	if !ok && found != one {
		panic("wrong fallback")
	}
	deep := m <= 512 && n <= 256
	row := []any{a.Name, m, n, ok, guess.Groups, one, found, p.RetainedBytes(), min(one, found), deep}
	if !deep {
		for range 21 {
			row = append(row, "")
		}
		w.row(append(row, 10*m)...)
		return
	}
	_, target := v.plan(guess.Groups, guess.Labels, orbit.Exact)
	tree, sign := v.plan(0, nil, orbit.Exact)
	g, e := orbit.GroupBound(a.A, m, n, false)
	must(e)
	_, upper := v.plan(g.Groups, g.Labels, orbit.Exact)
	if upper != g.Upper || g.Exact != (g.Lower == upper) {
		panic("unverified partition")
	}
	h, e := tree.GreedyGroups(a.A, 512*512)
	must(e)
	_, greedy := v.plan(h.Groups, h.Labels, orbit.Exact)
	if h.Lower > h.Upper || h.Lower > sign || greedy > h.Upper {
		panic("fixed sign comparison")
	}

	fixed, costs, e := orbit.CompileLinks(a.A, m, n, h.Labels, h.Groups, -1, false)
	must(e)
	if v.test(fixed) != greedy || slices.Min(costs) != greedy {
		panic("wrong fixed-group link prices")
	}
	summary := allBounds(a.A, m, n, false, costs, nil)
	lower := max(g.Lower, summary.joint)
	high := min(upper, target, greedy, sign, one)
	if g.EdgeLower != summary.edge || lower > high || target > found {
		panic("invalid universal bound")
	}
	row = append(row, target, sign, g.EdgeLower, g.Lower, upper, g.Groups,
		h.Lower, h.Upper, greedy, h.Groups, summary.row, summary.links, summary.mark, summary.weighted,
		summary.basic, summary.root, summary.size, summary.joint, lower, high, lower == high, 35*m)
	w.row(row...)
}
