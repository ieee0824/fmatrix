package blockquant

import (
	"fmatrix/lowbit"
	"math"
)

// A real node can stop and store one segment. Forest nodes are
// mandatory joins. err2[i] means exactly first+i intervals.
// leftCount is zero for a stop. Otherwise it gives the number of
// intervals allocated to the left subtree.
type node struct {
	first     int
	segment   lowbit.Segment
	a, b      *node
	err2      []float64
	leftCount []int
}

func (p *problem) forest(first, n, w int) *node {
	if n == 1 {
		if p.ordered != nil {
			v, _ := p.mergedTree(8*first, 0, w, p.extra)
			return v
		}
		return p.tree(8*first, 0, w, p.extra)
	}
	a := p.forest(first, n/2, w)
	b := p.forest(first+n/2, n-n/2, w)
	return join(a, b, p.extra, lowbit.Segment{}, 0)
}

func (p *problem) tree(row, start, w, extra int) *node {
	// Collapse a chain of nodes whose right half is empty. Their
	// clipped data and costs are identical.
	for w > p.minimum && p.k-start <= w/2 {
		w /= 2
	}
	g, c := p.interval(row, start, w)
	if w == p.minimum || extra == 0 {
		return &node{first: 1, segment: g, err2: []float64{c}}
	}
	a := p.tree(row, start, w/2, extra-1)
	b := p.tree(row, start+w/2, w/2, extra-1)
	return join(a, b, extra, g, c)
}

func join(a, b *node, extra int, g lowbit.Segment, cost float64) *node {
	v := &node{a: a, b: b, first: a.first + b.first, segment: g}
	offset := 0
	if g.Width != 0 {
		v.first = 1
		offset = 1
	}
	n := min(extra+1, len(a.err2)+len(b.err2)-1+offset)
	v.err2 = make([]float64, n)
	v.leftCount = make([]int, n)
	for i := range n {
		v.err2[i] = math.Inf(1)
	}
	if offset == 1 {
		v.err2[0] = cost
	}
	for i, x := range a.err2 {
		k := i + offset
		if k >= n {
			break
		}
		for j, y := range b.err2[:min(n-k, len(b.err2))] {
			if z := x + y; z < v.err2[k+j] {
				v.err2[k+j] = z
				v.leftCount[k+j] = a.first + i
			}
		}
	}
	// Traceback needs split decisions, never child costs.
	a.err2, b.err2 = nil, nil
	return v
}

func (v *node) appendTo(out []lowbit.Segment, n int) []lowbit.Segment {
	if n == 1 {
		return append(out, v.segment)
	}
	left := v.leftCount[n-v.first]
	out = v.a.appendTo(out, left)
	return v.b.appendTo(out, n-left)
}
