package hierarchy

import (
	"slices"
	"unsafe"
)

// A group multiplies the sum of source values by one common weight.
// For a positive correction delta*x_j already needed by an output,
// the group's source may be x_j or delta*x_j, decided at compile time.
type group struct {
	end    int
	factor int64
}
type operand struct {
	col, row int
	delta    int64
	scaled   bool
}
type reuse struct {
	ops    []operand
	groups []group
	saved  int
}

func (r *reuse) storage() uint64 {
	if r == nil {
		return 0
	}
	return uint64(unsafe.Sizeof(*r)) + space(r.ops) + space(r.groups)
}

// cover minimizes the number of extra factors. With distinct positive
// v the optional edges v -> v/delta form a forest. Force singletons,
// then process larger children first. On an uncovered edge the child
// has no other undecided edge, so taking the parent is always optimal.
func cover(v, d []int64) (map[int64]bool, bool) {
	seen := make(map[int64]bool, len(v))
	selected := map[int64]bool{1: true}
	var edges [][2]int64
	for j, x := range v {
		z := d[j]
		if x <= 0 || z <= 0 || seen[x] {
			return nil, false
		}
		seen[x] = true
		if z == 1 || x%z != 0 {
			selected[x] = true
			continue
		}
		edges = append(edges, [2]int64{x, x / z})
	}
	slices.SortFunc(edges, func(a, b [2]int64) int {
		if a[0] > b[0] {
			return -1
		}
		if a[0] < b[0] {
			return 1
		}
		return 0
	})
	for _, e := range edges {
		if !selected[e[0]] && !selected[e[1]] {
			selected[e[1]] = true
		}
	}
	return selected, true
}

func (h transfer) fold() *reuse {
	m := len(h.v)
	if len(h.corrections) != m {
		return nil
	}
	d, rows := make([]int64, m), make([]int, m)
	used := make([]bool, m)
	extra := 0
	for _, s := range h.corrections {
		if s.z <= 0 || d[s.j] != 0 || used[s.i] {
			return nil
		}
		used[s.i], d[s.j], rows[s.j] = true, s.z, s.i
		if s.z != 1 {
			extra++
		}
	}
	selected, ok := cover(h.v, d)
	if !ok {
		return nil
	}
	saved := 2*m - extra - (len(selected) - 1)
	if h.unit >= 0 {
		saved--
	}
	if saved <= 0 {
		return nil
	}

	// Keep an explicit order. Neither the group ordering nor iteration
	// order within a group depends on the map implementation.
	first := make(map[int64]int)
	var weights []int64
	var bins [][]operand
	for j, x := range h.v {
		scaled := !selected[x]
		if scaled {
			x /= d[j]
		}
		g, ok := first[x]
		if !ok {
			g = len(weights)
			first[x] = g
			weights = append(weights, x)
			bins = append(bins, nil)
		}
		bins[g] = append(bins[g], operand{j, rows[j], d[j], scaled})
	}
	r := &reuse{ops: make([]operand, 0, m), groups: make([]group, 0, len(bins)), saved: saved}
	for g, bin := range bins {
		r.ops = append(r.ops, bin...)
		r.groups = append(r.groups, group{len(r.ops), weights[g]})
	}
	return r
}

// ReuseCorrections tries to share positive permutation corrections
// with the inner products whenever the base coefficients are distinct.
// It retains the original coefficients for exact materialization.
// If no multiplier can be saved, that transfer keeps the ordinary code.
// Refit restores the coefficient layout without the optional sharing.
func (p *Matrix) ReuseCorrections() *Matrix {
	if p == nil {
		return nil
	}
	q := p.reuse()
	return &q
}
func (p *Matrix) reuse() Matrix {
	if p.split == nil || p.split.lines[0][0].full != nil {
		return *p
	}
	q, z := *p, *p.split
	for side := range 2 {
		for g := range 2 {
			l := &z.lines[side][g]
			tr := slices.Clone(l.transforms)
			for i, h := range tr {
				tr[i].reuse = h.fold()
			}
			l.transforms = tr
			children := make([]Matrix, len(l.children))
			for i := range children {
				children[i] = l.children[i].reuse()
			}
			l.children = children
		}
	}
	q.split = &z
	return q
}

func scaleBy(x, k int64) int64 {
	if k == 1 {
		return x
	}
	return k * x
}

func (r *reuse) forward(mid, small []int64, b, q int) {
	// The second half of the ordinary b-word scratch is free while
	// gathering a transfer column of length b/2.
	tmp := small[b/2:]
	for k, a := range r.ops {
		tmp[k] = scaleBy(small[a.col], a.delta)
	}
	start := 0
	var sum int64
	for idx, g := range r.groups {
		var t int64
		for k := start; k < g.end; k++ {
			a := r.ops[k]
			x := small[a.col]
			if a.scaled {
				x = tmp[k]
			}
			if k == start {
				t = x
			} else {
				t += x
			}
		}
		t = scaleBy(t, g.factor)
		if idx == 0 {
			sum = t
		} else {
			sum += t
		}
		start = g.end
	}
	for k, a := range r.ops {
		mid[a.row*b+q] = sum + tmp[k]
	}
}

func (r *reuse) backward(small, mid []int64, b, q int, sum int64) {
	start := 0
	for _, g := range r.groups {
		w := scaleBy(sum, g.factor)
		for _, a := range r.ops[start:g.end] {
			t := mid[a.row*b+q]
			if a.scaled {
				small[a.col] = scaleBy(w+t, a.delta)
			} else {
				small[a.col] = w + scaleBy(t, a.delta)
			}
		}
		start = g.end
	}
}
