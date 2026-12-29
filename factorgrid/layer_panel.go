package factorgrid

import "slices"

// layerClasses contains one last representative for each proportional
// column. The column ratios are compared exactly. Refinement carries
// the old class and the current ratio, not a hash of those two values.
type layerClasses struct {
	ids, rep []int
}

func classifyLayer(v view) layerClasses {
	n := v.cols
	ids, next, head := make([]int, n), make([]int, n), make([]int, n)
	list := make([]value, 0, n)
	count := 1
	var b buckets
	for i := 1; i < v.rows && count < n; i++ {
		list = b.sets(v, i, ids, head, next, list)
		count = len(list)
		ids, next = next, ids
	}
	return layerClasses{ids, representatives(ids, count)}
}

// With R <= S and R*S addressable, every intermediate product
// below has value at most R*S. Larger than R is an immediate miss
// for the smaller layer, even if the larger order would be valid.
func twoWeights(rows, cols, colors int) (k, r, s int, ok bool) {
	const limit = int(^uint(0) >> 1)
	if rows < 2 || cols < rows || cols > limit/rows || colors < 2 || colors-1 > rows/2 {
		return
	}
	r = colors - 1
	k, s = 2*r, r
	c := 1
	for j := 1; j <= r; j++ {
		c = c * (k - j + 1) / j
		if c > rows {
			return
		}
	}
	for c < rows && k < rows {
		k++
		c = c * k / (k - r)
	}
	if c != rows {
		return
	}
	for c < cols && s < k/2 {
		s++
		c = c * (k - s + 1) / s
	}
	ok = c == cols
	return
}

// Orient according to distinct labels, which can be in the opposite
// order from the physical lengths. Take the primitive scales before
// discarding copies. A non-representative row can determine their gcd.
type layerPanel struct {
	leveled
	left, right  layerClasses
	small, large binomial
	palette      []uint64
	freq         []int
	flipped      bool
}

func (p *layerPanel) value(i, j int) uint64 { return p.cell(p.left.rep[i], p.right.rep[j]) }

func inspectLayers(v view) (*layerPanel, bool) {
	if v.rows < 2 || v.cols < 2 {
		return nil, false
	}
	z, ok := v.level()
	if !ok {
		return nil, false
	}
	p := &layerPanel{leveled: z, left: classifyLayer(v.transpose()), right: classifyLayer(v)}
	if len(p.left.rep) > len(p.right.rep) {
		p.flipped = true
		p.left, p.right = p.right, p.left
		p.view = v.transpose()
		p.rowscale, p.colscale = z.colscale, z.rowscale
	}
	rows, cols := len(p.left.rep), len(p.right.rep)
	if rows < 2 {
		return nil, false
	}
	for j := range cols {
		a := p.value(0, j)
		idx := slices.Index(p.palette, a)
		if idx < 0 {
			if len(p.palette) >= profileLimit {
				return nil, false
			}
			idx = len(p.palette)
			p.palette = append(p.palette, a)
			p.freq = append(p.freq, 0)
		}
		p.freq[idx]++
	}
	k, r, s, ok := twoWeights(rows, cols, len(p.palette))
	if !ok {
		return nil, false
	}
	p.small, ok = combinations(k, r, rows)
	if !ok {
		return nil, false
	}
	if r == s {
		p.large = p.small
	} else {
		p.large, ok = combinations(k, s, cols)
		if !ok {
			return nil, false
		}
	}
	return p, true
}
