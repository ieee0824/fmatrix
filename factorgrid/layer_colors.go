package factorgrid

import "slices"

// When 2s=k, either endpoint may be made the containment color by
// complementing the column sets. Count labels, never physical copies.
func (p *layerPanel) containment() (uint64, bool) {
	k, r, s := p.small.k, p.small.r, p.large.r
	want := p.large.at(k-r, s-r)
	var end uint64
	ties := 0
	for i, n := range p.freq {
		if n < want {
			return 0, false
		}
		if n == want {
			ties++
			if end == 0 || p.palette[i] < end {
				end = p.palette[i]
			}
		}
	}
	if 2*s == k {
		return end, ties == 2
	}
	return end, ties == 1
}

// Recover the origin's neighbors. In a rectangle, count common
// supersets. In a square, compare the common neighbors for the
// possible colors of a one-point exchange instead.
func (p *layerPanel) neighbors(end uint64) []int {
	k, r, s := p.small.k, p.small.r, p.large.r
	need := r * (k - r)
	var adj, base []int
	for j := range p.right.rep {
		if p.value(0, j) == end {
			base = append(base, j)
		}
	}
	if s > r {
		want := p.large.at(k-r-1, s-r-1)
		for i := 1; i < len(p.left.rep); i++ {
			hits := 0
			for _, j := range base {
				if p.value(i, j) == end {
					hits++
				}
			}
			if hits == want {
				adj = append(adj, i)
			}
		}
	} else {
		if len(base) != 1 {
			return nil
		}
		var neighbor uint64
		for t, c := range p.palette {
			if c == end || p.freq[t] != need || neighbor != 0 && neighbor < c {
				continue
			}
			for i := 1; i < len(p.left.rep); i++ {
				if p.value(i, base[0]) != c {
					continue
				}
				hits := 0
				for j := range p.right.rep {
					if p.value(0, j) == c && p.value(i, j) == c {
						hits++
					}
				}
				// In J(6,3), both orders of the interior colors can be real.
				if hits == k-2 {
					neighbor = c
				}
				break
			}
		}
		if neighbor == 0 {
			return nil
		}
		for i := 1; i < len(p.left.rep); i++ {
			if p.value(i, base[0]) == neighbor {
				adj = append(adj, i)
			}
		}
	}
	if len(adj) != need {
		return nil
	}
	return adj
}

// A single adjacent pair realizes every consecutive pair of
// deficit colors, and no other edge. Deficit is r-|X intersect Y|.
func (p *layerPanel) orderColors() (w []uint64, adj []int, ok bool) {
	end, valid := p.containment()
	if !valid {
		return nil, nil, false
	}
	k, r, s := p.small.k, p.small.r, p.large.r
	w = make([]uint64, r+1)
	w[0] = end
	if r == 1 {
		for _, c := range p.palette {
			if c != end {
				w[1] = c
			}
		}
		return w, nil, w[1] != 0
	}
	adj = p.neighbors(end)
	if len(adj) == 0 {
		return nil, nil, false
	}
	for d := 0; d < r; d++ {
		for j := range p.right.rep {
			if p.value(0, j) != w[d] {
				continue
			}
			v := p.value(adj[0], j)
			if v == w[d] || d > 0 && v == w[d-1] {
				continue
			}
			if w[d+1] != 0 && w[d+1] != v {
				return nil, nil, false
			}
			w[d+1] = v
		}
		if w[d+1] == 0 || slices.Contains(w[:d+1], w[d+1]) {
			return nil, nil, false
		}
	}
	for d, c := range w {
		j := slices.Index(p.palette, c)
		if j < 0 || p.freq[j] != p.small.at(r, d)*p.large.at(k-r, s-r+d) {
			return nil, nil, false
		}
	}
	return w, adj, true
}
