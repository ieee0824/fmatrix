package factorgrid

import "slices"

// A frame starts with the origin, taken as points [0,t).
// Position t exchanges 0 for t. Position i with 0<i<t
// exchanges i for t, and i>t exchanges 0 for i.
func (p *layerPanel) frame(adj []int, d func(i, j int) int) []int {
	k, r := p.small.k, p.small.r
	if r == 1 {
		f := make([]int, k)
		for i := range f {
			f[i] = i
		}
		return f
	}
	// A column can contain the entire difference of two rows while
	// avoiding the opposite difference. Thus the largest absolute
	// change of deficit between any two rows equals their distance.
	near := func(i, h int) bool {
		for j := range p.right.rep {
			a, b := d(i, j), d(h, j)
			if a < 0 || b < 0 || a > b+1 || b > a+1 {
				return false
			}
		}
		return true
	}
	pivot := adj[0]
	var drop, add []int
	for _, u := range adj[1:] {
		if !near(pivot, u) {
			continue
		}
		if len(drop) == 0 || near(drop[0], u) {
			drop = append(drop, u)
		} else {
			add = append(add, u)
		}
	}
	if len(add) < len(drop) {
		drop, add = add, drop
	}
	if len(drop) != r-1 || len(add) != k-r-1 {
		return nil
	}
	f := make([]int, k)
	copy(f[1:r], drop)
	f[r] = pivot
	copy(f[r+1:], add)
	return f
}

// Integrate membership differences along the frame edges. A
// comparison color not in the proposed profile gives deficit -1.
func (b binomial) rankFromOpposite(f []int, t int, d func(i, j int) int) []int {
	if len(f) != b.k {
		return nil
	}
	n := b.at(b.k, b.r)
	out, used := make([]int, n), make([]bool, n)
	z := make([]int, b.k)
	for j := range out {
		base := d(f[0], j)
		if base < 0 {
			return nil
		}
		low := 0
		for i, u := range f[1:] {
			v := d(u, j)
			if v < 0 || base > v+1 || v > base+1 {
				return nil
			}
			z[i+1] = base - v
		}
		for i := 1; i < t; i++ {
			z[i] = z[t] - z[i]
		}
		for _, a := range z {
			low = min(low, a)
		}
		count, rank := 0, 0
		for i, a := range z {
			if a == low {
				continue
			}
			count++
			if a != low+1 || count > b.r {
				return nil
			}
			rank += b.at(i, count)
		}
		if count != b.r || used[rank] {
			return nil
		}
		used[rank], out[j] = true, rank
	}
	return out
}

// The column frame is known once the column ranks are recovered.
// Swapping point a for b in [0,s) gives rank C(b,s)+s-1-a.
func (p *layerPanel) recoverRanks(w []uint64, adj []int) (row, col []int) {
	d := func(i, j int) int { return slices.Index(w, p.value(i, j)) }
	f := p.frame(adj, d)
	col = p.large.rankFromOpposite(f, p.small.r, d)
	if col == nil {
		return nil, nil
	}
	index := make([]int, len(col))
	for i, x := range col {
		index[x] = i
	}
	s := p.large.r
	f[0] = index[0]
	for i := 1; i < s; i++ {
		f[i] = index[s-i]
	}
	for i := s; i < len(f); i++ {
		f[i] = index[p.large.at(i, s)+s-1]
	}
	row = p.small.rankFromOpposite(f, s, func(i, j int) int { return d(j, i) })
	return row, col
}
