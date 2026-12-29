package factorgrid

// Add a lower degree i to a pass currently starting at degree j.
// The terminal has degree h = the larger endpoint weight. Since
// control depends on the largest active nonidentity degree, it
// appears exactly when the first such degree enters the pass.
type degreeStep struct {
	words int
	lost  uint64
}

type degreePrices struct {
	levels []int
	step   [][]degreeStep
	copies uint64
}

func (p *DegreePlan) prices() (degreePrices, error) {
	var t degreePrices
	for i, w := range p.diag {
		if w != 0 {
			t.levels = append(t.levels, i)
		}
	}
	t.copies = uint64(p.Rows()-p.m) + uint64(p.Cols()-p.n)
	h := max(p.r, p.s)
	n := len(t.levels)
	t.step = make([][]degreeStep, n)
	for i, x := range t.levels {
		t.step[i] = make([]degreeStep, n+1)
		// The costs telescope over successive requested degrees. If
		// the next one y is skipped, additions that hit x and y must
		// be repeated through the next selected degree minus one.
		var lost uint64
		for j := i + 1; j <= n; j++ {
			y := h
			if j < n {
				y = t.levels[j]
			}
			w := p.sizes[x]
			if y > x {
				first, _ := bandChoose(p.k-1, x)
				last, _ := bandChoose(p.k-y+x, x)
				w += first - last
			}
			if y == h && x > 0 && x < h {
				w += 3*(h+1) + 2*(x+1)
			}
			if j > i+1 {
				low := t.levels[j-1]
				for _, a := range [2]int{p.r, p.s} {
					v, ok := holeRange(p.k, a, uint64(1)<<x, low, y)
					if !ok {
						return t, ErrShape
					}
					lost += uint64(v)
				}
			}
			t.step[i][j] = degreeStep{w, lost}
		}
	}
	return t, nil
}

// If a cut makes t larger in one direction it makes it larger
// by the same amount in the other direction. The initial direction
// difference includes the unequal number of physical copies.
func (p *DegreePlan) splitRoom() uint64 {
	return uint64(maxBandInt - max(p.forward.Additions, p.reverse.Additions))
}

func (t *degreePrices) singletonFits(limit int) bool {
	for i := range t.levels {
		if t.step[i][len(t.levels)].words > limit {
			return false
		}
	}
	return true
}
