package main

import (
	"slices"

	"fmatrix/orbit"
)

// Never minimize over a link count until the two lower bounds
// being combined refer to the same count. Each method can have
// a different minimizing tree, or no feasible witness at all.
type prices struct {
	edge, row, links, mark, weighted, basic, root, size, joint int
}

func newPrices(initial int) prices {
	return prices{initial, initial, initial, initial, initial, initial, initial, initial, initial}
}

func (p *prices) minimize(x prices) {
	p.edge = min(p.edge, x.edge)
	p.row = min(p.row, x.row)
	p.links = min(p.links, x.links)
	p.mark = min(p.mark, x.mark)
	p.weighted = min(p.weighted, x.weighted)
	p.basic = min(p.basic, x.basic)
	p.root = min(p.root, x.root)
	p.size = min(p.size, x.size)
	p.joint = min(p.joint, x.joint)
}

// The caller supplies either a feasible fixed-group price for
// each number of links or the exact optima by enumeration.
func allBounds(a []int64, m, n int, no bool, upper []int, observe func(prices, int)) prices {
	link, err := orbit.LinkBounds(a, m, n, no)
	must(err)
	weight, err := orbit.LinkBoundsWeighted(a, m, n, no)
	must(err)
	size, err := orbit.SizeBounds(a, m, n, no)
	must(err)
	if len(link) != n || len(weight) != n || len(size) != n || len(upper) != n {
		panic("profile length")
	}
	result := newPrices(2*m*n + n)
	for k, b := range link {
		s, t := size[k], weight[k]
		p := prices{2*b.EdgeTerms + k, b.RowLower, b.UnmarkedLower, b.Lower, t.Lower, s.Basic, s.RootLower, s.Lower, max(s.Lower, t.Lower)}
		if p.links < max(p.row, p.edge) || p.mark < p.links || p.weighted < p.mark || p.root < p.basic ||
			p.size < p.root || p.joint > upper[k] || t.UnmarkedLower != p.links || b.Lower != max(p.links, b.MarkLower) ||
			t.Lower != max(p.links, t.MarkLower) || 2*b.PlainTerms+k < upper[k] {
			panic("inconsistent bounds")
		}
		result.minimize(p)
		if observe != nil {
			observe(p, upper[k])
		}
	}
	if result.joint > slices.Min(upper) {
		panic("wrong unrestricted bound")
	}
	return result
}
