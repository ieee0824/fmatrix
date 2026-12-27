//go:build !armprobe || stepsprobe

package indexpanel

import "math/bits"

// FenceSearch gives separate counts for checking the recognition
// conditions, short matches tried here and the fallback suffix scan.
// Tests counts index comparisons, candidate visits and extension
// attempts. Rows of size <=128 fit in two words.
type FenceSearch struct {
	StepSearch
	Path                             string
	Tests, Parents, Extensions, Hits int
}

type fenceIndex struct {
	x           []shiftMask
	table       []uint16
	link        [2][]uint16
	first       []uint16
	right, left []uint16
	parity      [2]int
	limit       int
	info        FenceSearch
}

// hash pairs a change and its negative, since either can start a
// forward or reversed copy. Equality is always checked in full.
func fenceHash(a, b uint64) int {
	// Mix the words before folding. A rotated copy of a column
	// group would otherwise cancel the original on every row.
	h := uint32(a)*0x9e3779b1 + bits.RotateLeft32(uint32(a>>32)*0x85ebca77, 7)
	h ^= bits.RotateLeft32(uint32(b)*0xc2b2ae3d, 13) + bits.RotateLeft32(uint32(b>>32)*0x27d4eb2f, 19)
	h ^= h >> 16
	h *= 0x7feb352d
	h ^= h >> 15
	return int(h)
}
func fenceOpp(d shiftDiff) shiftDiff { return shiftDiff{d[2], d[3], d[0], d[1]} }

func (g *fenceIndex) tick() bool { g.info.Tests++; return g.info.Tests <= g.limit }

func (g *fenceIndex) create(h int) bool {
	clear(g.table)
	mask := len(g.table) - 1
	x := g.x
	link := g.link[h-1]
	for t := 0; t+h < len(x); t++ {
		d := shiftChange(x[t], x[t+h])
		// The XOR mask alone can collide for different sign patterns.
		// A single input word can supply both positive and negative bits.
		z := d
		if z[0] > z[2] || z[0] == z[2] && z[1] > z[3] {
			z = fenceOpp(z)
		}
		a := bits.RotateLeft64(z[0], 17) ^ z[2]
		b := bits.RotateLeft64(z[1], 17) ^ z[3]
		pos := fenceHash(a, b) & mask
		for {
			if !g.tick() {
				return false
			}
			j := int(g.table[pos]) - 1
			if j < 0 {
				break
			}
			z := shiftChange(x[j], x[j+h])
			if z == d || z == fenceOpp(d) {
				link[t] = uint16(j + 1)
				break
			}
			pos = (pos + 1) & mask
		}
		g.table[pos] = uint16(t + 1)
	}
	return true
}

func (g *fenceIndex) history() bool {
	clear(g.table)
	mask := len(g.table) - 1
	g.first = make([]uint16, len(g.x))
	g.parity = [2]int{len(g.x), len(g.x)}
	for t, v := range g.x {
		p := shiftWeight(v) & 1
		if t < g.parity[p] {
			g.parity[p] = t
		}
		pos := fenceHash(v[0], v[1]) & mask
		for {
			if !g.tick() {
				return false
			}
			id := g.table[pos]
			if id == 0 {
				g.table[pos] = uint16(t + 1)
				g.first[t] = uint16(t)
				break
			}
			if g.x[id-1] == v {
				g.first[t] = id - 1
				break
			}
			pos = (pos + 1) & mask
		}
	}
	return true
}

// After history, reuse the hash table for maximal runs of period
// two, including constant runs. Both lengths include row i.
func (g *fenceIndex) runs() {
	m := len(g.x)
	g.right, g.left = g.table[:m], g.table[m:2*m]
	for i, v := range g.x {
		g.left[i] = uint16(min(i+1, 2))
		if i >= 2 && v == g.x[i-2] {
			g.left[i] = g.left[i-1] + 1
		}
	}
	for i := m - 1; i >= 0; i-- {
		g.right[i] = uint16(min(m-i, 2))
		if i+2 < m && g.x[i] == g.x[i+2] {
			g.right[i] = g.right[i+1] + 1
		}
	}
}

func (g *fenceIndex) floor(t, h int) shiftPrice {
	c := 0
	for j := 0; j < h; j++ {
		w := shiftWeight(g.x[t+j])
		if w == 0 || int(g.first[t+j]) < t {
			continue
		}
		c++
		if w >= 2 && g.parity[(w&1)^1] >= t {
			c++
		}
	}
	return shiftPrice{5 + h + c, c}
}

func (g *fenceIndex) extend(t, p, h, reach int, flags byte, s *priceState) bool {
	inc := shiftDir(flags)
	if inc > 0 {
		reach = min(reach, t-p)
	} else {
		reach = min(reach, p+1)
	}
	n := h + 1
	// The best suffix price through the clipped end already
	// dominates all later choices, regardless of this parent's price.
	if reach > n {
		reach = s.upper.minima.end(t+reach) - t
	}
	// With period two on both sides, the first signed change
	// either alternates in sign (h=1) or stays zero (h=2).
	if n < reach && int(g.right[t]) > n {
		span := int(g.right[p])
		if inc < 0 {
			span = int(g.left[p])
		}
		n = max(n, min(span, int(g.right[t]), reach))
	}
	for n < reach {
		if !g.tick() {
			return false
		}
		g.info.Extensions++
		a := shiftChange(g.x[t+n-h], g.x[t+n])
		b := shiftChange(g.x[p+inc*(n-h)], g.x[p+inc*n])
		if flags&shiftSubtract != 0 {
			b = fenceOpp(b)
		}
		if a != b {
			break
		}
		n++
	}
	s.offer(t, shiftMatch{uint16(p), uint16(n), flags})
	return true
}

// Reach is the number of consecutive starts with a disjoint signed
// source of minimum length, plus the period. Any longer copy would
// have a minimum-length subcopy at the first missing start.
func (g *fenceIndex) scan(t, h, reach int, s *priceState) (int, bool) {
	link := g.link[h-1]
	q := int(link[t]) - 1
	for q >= 0 && q+h >= t {
		q = int(link[q]) - 1
	}
	if q < 0 {
		return 0, true
	}
	reach = min(t, max(h, reach)+1)
	_, lower := s.upper.best(t, reach, g.floor(t, h))
	if !lower.less(s.upper.dp[t]) {
		return reach, true
	}
	d := shiftChange(g.x[t], g.x[t+h])
	if h == 1 && reach == 2 && t >= 4 && d == (shiftDiff{}) {
		// Try one bit-cleared ancestor, with no restriction on which
		// other sources will be visited if it misses the lower bound.
		b := t >> 2
		p := t - 4*(b&-b)
		if !g.tick() {
			return 0, false
		}
		if g.x[p] == g.x[p+1] {
			s.offer(t, shiftMatch{uint16(p), 2, 0})
			if !lower.less(s.upper.dp[t]) {
				g.info.Hits++
				return reach, true
			}
		}
	}
	// For a wholly two-periodic input, the latest two disjoint
	// starts cover all residues. For each one the longest reversed
	// parent is here, the longest forward parent starts at q mod 2.
	periodic := int(g.right[0]) == len(g.x)
	for ; q >= 0; q = int(link[q]) - 1 {
		if periodic && q < t-h-2 {
			break
		}
		if !g.tick() {
			return 0, false
		}
		g.info.Parents++
		z := shiftChange(g.x[q], g.x[q+h])
		for dir := 0; dir < 2; dir++ {
			src := q + dir*h
			if periodic && dir == 0 {
				src &= 1
			}
			f := byte(h-1)*shiftTwo | byte(dir)*shiftReverse
			if z == d {
				if !g.extend(t, src, h, reach, f, s) {
					return 0, false
				}
				if !lower.less(s.upper.dp[t]) {
					return reach, true
				}
			}
			if z == fenceOpp(d) {
				if !g.extend(t, src, h, reach, f|shiftSubtract, s) {
					return 0, false
				}
				if !lower.less(s.upper.dp[t]) {
					return reach, true
				}
			}
			z = fenceOpp(z)
		}
	}
	return reach, true
}

func fencePlan(x []shiftMask, k, budget int) (*TranslatePlan, FenceSearch) {
	m := len(x)
	g := fenceIndex{x: x, table: make([]uint16, 1<<bits.Len(uint(2*m-1))), limit: budget}
	for i := range 2 {
		g.link[i] = make([]uint16, m)
		if !g.create(i + 1) {
			return nil, g.info
		}
	}
	if !g.history() {
		return nil, g.info
	}
	g.runs()
	s := priceState{x: x, choice: make([]shiftMatch, m), upper: newPriceSuffix(m), limit: -1}
	var reach [2]int
	for t := m - 1; t >= 0; t-- {
		s.choice[t].length = 1
		s.upper.dp[t] = shiftLiteralPrice(x[t]).plus(s.upper.dp[t+1])
		for h := 2; h >= 1; h-- {
			if h == 1 && t+2 <= m {
				s.upper.minima.push(s.upper.dp, t+2)
			}
			r, ok := g.scan(t, h, reach[h-1], &s)
			if !ok {
				return nil, g.info
			}
			reach[h-1] = r
		}
	}
	c := s.upper.dp[0]
	g.info.ParentSearch = ParentSearch{Bytes: c.size, Adds: c.adds, Lower: c.size, LowerAdds: c.adds}
	g.info.Path = "links"
	return shiftEncode(x, k, s.choice, c.size), g.info
}

// PackFence tries proved mixed-radix blocks, then a bounded search
// over equal signed differences. Failure to finish within 24*m tests
// falls back to the complete original price search, with its own
// optional per-side cap. A cap can affect bytes but never product values.
func PackFence(a []int8, m, k, probes int) (*TranslatePlan, FenceSearch, error) {
	if probes < -1 {
		return nil, FenceSearch{}, ErrShape
	}
	x, err := shiftRows(a, m, k)
	if err != nil {
		return nil, FenceSearch{}, err
	}
	if p, info := stepPlan(x, k); p != nil {
		return p, FenceSearch{StepSearch: info, Path: "steps"}, nil
	}
	p, info := fencePlan(x, k, 24*m)
	if p != nil {
		return p, info, nil
	}
	choice, base := priceAll(x, 2, probes)
	info.ParentSearch = base
	info.Path = "suffix"
	return shiftEncode(x, k, choice, base.Bytes), info, nil
}
