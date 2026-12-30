package factorgrid

// offset is the contribution from a single side of the matrix.
// Different entries on the same side must have different offsets.
// value is an aggregated input wire or an accumulated output wire.
type centerCell struct {
	offset int
	value  wire
}

func (o *centerDelta) direct(b *linearBuilder, rows, cols []centerCell, h, neg int) {
	if len(cols) == 0 {
		return
	}
	for i, r := range rows {
		if b.full {
			return
		}
		y := r.value
		for _, c := range cols {
			y = b.add(y, b.scale(c.value, o.term(h, neg, r.offset+c.offset)))
		}
		rows[i].value = y
	}
}

// Split off large deviations before allocating any padded arrays.
// Use the half-open interval [-radius,radius) to fit a power of two.
// A deviation of exactly +radius is charged to the tail as well.
func centerInside(offset, origin, radius int) bool {
	return -radius <= offset-origin && offset-origin < radius
}

// boundary adds the contribution for one subset. A true return value
// denotes the case where the three-product recurrence was actually used.
func (o *centerDelta) boundary(b *linearBuilder, rows, cols []centerCell, h, neg, u, v, radius int) bool {
	var a, d int
	for _, r := range rows {
		if centerInside(r.offset, u, radius) {
			a++
		}
	}
	for _, c := range cols {
		if centerInside(c.offset, v, radius) {
			d++
		}
	}
	n := 2 * radius
	price := 1
	for s := n; s > 1; s >>= 1 {
		price *= 3
	}
	if a*d <= price {
		// When the interior is small its entire Cartesian product is cheap.
		// The remaining products all involve at least one tail representative.
		o.direct(b, rows, cols, h, neg)
		return false
	}
	z := make([]wire, n)
	var tail []centerCell
	for _, c := range cols {
		if centerInside(c.offset, v, radius) {
			z[c.offset-v+radius] = c.value
		} else {
			tail = append(tail, c)
		}
	}
	weights := make([]int64, 2*n-1)
	for t := range weights {
		weights[t] = o.term(h, neg, u+v+t-n)
	}
	w := make([]wire, n)
	centerHankel(b, w, weights, z)
	for i, r := range rows {
		if b.full {
			return true
		}
		if centerInside(r.offset, u, radius) {
			rows[i].value = b.add(r.value, w[r.offset-u+radius])
			o.direct(b, rows[i:i+1], tail, h, neg)
		} else {
			o.direct(b, rows[i:i+1], cols, h, neg)
		}
	}
	return true
}

// y_i = sum_j g[i+j] x_j. For n a power of two the four quadrants
// are A,B,B,C. Compute B(x0+x1) once, then add (A-B)x0 and (C-B)x1.
// The coefficient vector has length 2*n-1. Output starts at zero.
func centerHankel(b *linearBuilder, y []wire, g []int64, x []wire) {
	if b.full {
		return
	}
	n := len(x)
	if n == 1 {
		y[0] = b.scale(x[0], g[0])
		return
	}
	k := n / 2
	sum := make([]wire, k)
	for i := range sum {
		sum[i] = b.add(x[i], x[i+k])
	}
	common := make([]wire, k)
	centerHankel(b, common, g[k:k+n-1], sum)
	diff := make([]int64, n-1)
	for _, off := range [2]int{0, k} {
		for i := range diff {
			diff[i] = g[i+off*2] - g[i+k]
		}
		centerHankel(b, y[off:off+k], diff, x[off:off+k])
		for i, v := range common {
			y[off+i] = b.add(y[off+i], v)
		}
	}
}
