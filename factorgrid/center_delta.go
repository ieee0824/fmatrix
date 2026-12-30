package factorgrid

// If the two centers agree on a changed point, the mixed term
// increments the argument of F. Otherwise it decrements it.
// D(h,l,v) = (-1)^l Delta^h F(c + v - l), with c=|P & Q|.
// Extend F with zeros *before* differencing. In particular the
// difference starting at -1 is not necessarily zero.
type centerDelta struct {
	base, width, depth int
	table, choose      []int64
}

func makeCenterDelta(c, d int, profile []int64) centerDelta {
	// At either end of each difference a point contributes in [-1,1]
	// and changes the original overlap by at most one per membership flip.
	lo, hi := max(-64, c-2*d), min(64, c+2*d)
	width := hi - lo + 1
	o := centerDelta{base: c - lo, width: width, depth: d,
		table: make([]int64, (d+1)*width), choose: make([]int64, (d+1)*(d+2)/2)}
	for t := max(lo, 0); t <= hi && t < len(profile); t++ {
		o.table[t-lo] = profile[t]
	}
	o.choose[0] = 1
	for h := 1; h <= d; h++ {
		row := h * width
		for i := 0; i+h < width; i++ {
			o.table[row+i] = o.table[row-width+i+1] - o.table[row-width+i]
		}
		at := h * (h + 1) / 2
		o.choose[at], o.choose[at+h] = 1, 1
		for i := 1; i < h; i++ {
			o.choose[at+i] = o.choose[at-h+i-1] + o.choose[at-h+i]
		}
	}
	return o
}

func (o *centerDelta) term(h, negative, v int) int64 {
	start := o.base + v - negative
	// Zero padding is also used when computing a convolution. Every
	// real pair in its support has both endpoints inside the table.
	if start < 0 || h > o.depth || start+h >= o.width {
		return 0
	}
	z := o.table[o.width*h+start]
	if negative&1 != 0 {
		return -z
	}
	return z
}

func (o *centerDelta) binom(n, j int) int64 { return o.choose[n*(n+1)/2+j] }

func centerTriangle(r int) int {
	if r < 0 {
		return 0
	}
	return (r + 1) * (r + 2) / 2
}

// centerRectangle counts pairs i in [0,p], j in [0,q] with i+j <= r.
func centerRectangle(p, q, r int) int {
	return centerTriangle(r) - centerTriangle(r-p-1) - centerTriangle(r-q-1) + centerTriangle(r-p-q-2)
}

// Close all subsets of the p positive and q negative remaining common
// points. Only final degrees in [first,last] belong to this bucket.
// The complete sum is a shift. For a wide band, remove both tails.
func (o *centerDelta) close(h, negative, v, p, q, first, last int) int64 {
	a, b := max(0, first-h), min(p+q, last-h)
	if a > b {
		return 0
	}
	full := (p + 1) * (q + 1)
	selected := centerRectangle(p, q, b) - centerRectangle(p, q, a-1)
	if 2*selected <= full {
		return o.diagonals(h, negative, v, p, q, a, b)
	}
	return o.term(h, negative, v+p-q) -
		o.diagonals(h, negative, v, p, q, 0, a-1) -
		o.diagonals(h, negative, v, p, q, b+1, p+q)
}
func (o *centerDelta) diagonals(h, negative, v, p, q, lo, hi int) int64 {
	var z int64
	for r := lo; r <= hi; r++ {
		for i := max(0, r-q); i <= min(p, r); i++ {
			j := r - i
			z += o.binom(p, i) * o.binom(q, j) * o.term(h+r, negative+j, v)
		}
	}
	return z
}
