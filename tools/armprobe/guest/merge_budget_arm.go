//go:build arm && armprobe && !columns && factorprobe && mergeprobe && !layerprobe && tapeprobe && budgetprobe

package main

import "fmatrix/factorgrid"

const layerModes = 11

func compileLayer(id int, a []int64, m, n, w int) (factorProgram, error) {
	if id == 0 || id == 8 {
		p, err := factorgrid.CompileMerge(a, m, n, factorgrid.MergeOptions{Mode: factorgrid.MergeIntervals})
		if err != nil || id == 0 {
			return p, err
		}
		return guestFootprint(p, w)
	}
	var e []factorgrid.MergeTerm
	byRows := id == 7
	input, output := n, m
	if byRows {
		input, output = m, n
	}
	count := make([]int, output)
	for j, x := range a {
		if x == 0 {
			continue
		}
		e = append(e, factorgrid.MergeTerm{Row: j / n, Col: j % n, Value: x})
		if byRows {
			count[j%n]++
		} else {
			count[j/n]++
		}
	}
	seen := make([]bool, input)
	d := 0
	for _, x := range e {
		i, j := x.Row, x.Col
		if byRows {
			i, j = j, i
		}
		if count[i] > 1 && !seen[j] {
			d++
			seen[j] = true
		}
	}
	h, err := guestBudget(d, id)
	if err != nil {
		return nil, err
	}
	p, z, err := factorgrid.CompileMergeHierarchy(e, m, n, h, factorgrid.MergeSearchOptions{ByRows: byRows})
	if err != nil {
		return nil, err
	}
	if z.Active != d || z.Rows > len(e) || z.Symbols > 2*len(e) {
		panic("budget: local counts")
	}
	if id == 6 || id == 7 {
		return guestFootprint(p, w)
	}
	return p, nil
}

func guestFootprint(p *factorgrid.MergeTree, w int) (factorProgram, error) {
	t, s, e := p.FootprintTapeFor(0, w)
	if e != nil {
		return nil, e
	}
	if !s.Exact() || s.WorkWords != t.WorkLenFor(w) {
		panic("budget: footprint")
	}
	return mergePanel{t, w}, nil
}

func guestBudget(d, id int) (factorgrid.MergeHierarchy, error) {
	if id == 1 {
		plan, err := factorgrid.DesignMergeDegreeCover(d, 4)
		return plan.Hierarchy, err
	}
	plan, err := factorgrid.DesignMergeBudget(d, 8, 3*uint64(d))
	if err != nil {
		return nil, err
	}
	if id == 2 {
		return plan.Hierarchy, nil
	}
	degree, cover := 8, plan.Lower
	var expected uint64
	switch d {
	case 39:
		degree, cover, expected = 4, 4, 46
	case 95:
		degree, cover, expected = 4, 5, 115
	case 174:
		degree, cover, expected = 4, 6, 189
	case 573:
		degree, cover, expected = 5, 7, 680
	case 778:
		degree, cover, expected = 4, 8, 807
	}
	x, err := factorgrid.OptimizeMergeSplits(d, degree, cover, 1<<18)
	if err != nil {
		return nil, err
	}
	if expected != 0 && (x.Splits != expected || !x.Exact()) {
		panic("budget: repair")
	}
	if id == 3 {
		return x.Hierarchy, nil
	}
	mode := factorgrid.MergeJoinMinimax
	switch id {
	case 5:
		mode = factorgrid.MergeJoinFlat
	case 9:
		mode = factorgrid.MergeJoinEnds
	case 10:
		mode = factorgrid.MergeJoinLeft
	}
	h, y, err := factorgrid.RejoinMergeHierarchy(d, x.Hierarchy, mode)
	if err == nil && y.Cover > x.Cover {
		panic("budget: bad connector")
	}
	return h, err
}
