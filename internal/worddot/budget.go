package worddot

// budget bounds the sums of positive weights and magnitudes of negative
// weights separately on every row of one panel. The two witnesses need
// not be the same row. Up to 256 units per sign fit in a halfword.
type budget struct{ pos, neg uint16 }

// PackBudget adds four bytes per panel to the centered representation.
func PackBudget(a []int8, m, k, w, q int) (*Planes, error) {
	return packCentered(a, m, k, w, q, true, false)
}

// tail takes a single pass from either extreme of the residual histogram
// to the median. Positive or negative weight is assigned to the most
// valuable available locations until its budget is exhausted.
func (b allowance) tail(hist *[512]uint16, from, mid, step int32, u, v uint32) (uint32, uint32) {
	p, n := uint32(b.pos), uint32(b.neg)
	var pos, neg, rank uint32
	for i := from; i != mid && (p > 0 || n > 0); i += step {
		num := uint32(hist[i+256])
		if num == 0 {
			continue
		}
		x, y := min(p, num*v), min(n, num*u)
		if b.levels != nil {
			x = min(p, capacity(b.levels[:v], rank, num))
			y = min(n, capacity(b.levels[v:], rank, num))
			rank += num
		}
		d := uint32((mid - i) * step)
		pos += x * d
		neg += y * d
		p -= x
		n -= y
	}
	return pos, neg
}

// For Budget, pos and neg hold the two attainable endpoint magnitudes,
// before common-factor removal. In ordinary modes they hold coefficient
// masses. On negating an edge the two representations both swap.
func (b allowance) bounds(hist *[512]uint16, low, mid, high int32, w int) (uint32, uint32) {
	u := uint32(1 << (w - 1))
	v := u - 1
	la, lb := b.tail(hist, low, mid, 1, u, v)
	ha, hb := b.tail(hist, high, mid, -1, u, v)
	return ha + lb, la + hb
}
