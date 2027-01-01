package main

// A second linear form collects the low and middle rows of several
// triples. Its digits deliberately overlap. For each triple the two
// moduli are coprime. Consequently the first discrepancy between the
// two representations must be divisible by their product.
type checkRows struct {
	height, n, mod, per, packets int
	base, weight                 []int
	left, product, verify        []float32
	fallback                     bool
}
type checkStats struct {
	suspect, changed, dots int
	fallback               bool
}

func (r *rowData) checkLayout() (h, modulus, per, packets int) {
	h = (r.m + 2) / 3
	modulus, per = 6, 2
	switch {
	case r.k <= 512:
		modulus, per = 3, 5
	case r.k <= 768:
		modulus, per = 4, 4
	case r.k <= 1024:
		modulus, per = 6, 3
	}
	packets = (h + per - 1) / per
	return
}
func (r *rowData) checkRows() *checkRows {
	h, modulus, per, packets := r.checkLayout()
	p := &checkRows{height: h, n: r.n, mod: modulus, per: per, packets: packets, base: make([]int, h),
		weight: make([]int, 3*h), left: make([]float32, (h+packets)*r.k), product: make([]float32, (h+packets)*r.n), verify: make([]float32, r.n)}
	p.pack(r)
	return p
}

// All three destination arrays must be zeroed on entry, including
// the padded rows of the last packet. Also used without a Go allocator.
func (p *checkRows) pack(r *rowData) {
	h, modulus, per := p.height, p.mod, p.per
	p.fallback = false
	for i, x := range r.a {
		if x != 0 {
			p.weight[i/r.k]++
		}
	}
	for i := range h {
		x, y, z := p.weight[i], p.weight[i+h], p.weight[i+2*h]
		b := energyBase(x, y, z)
		if modulus%3 == 0 && b%3 == 0 {
			b -= 2
		}
		if max(x, y)+b/2+4 >= modulus*b {
			p.fallback = true
			return
		}
		p.base[i] = b
		aux := p.left[(h+i/per)*r.k:][:r.k]
		scale := 1
		for j := 0; j < i%per; j++ {
			scale *= modulus * modulus
		}
		for j := range r.k {
			a := int(r.a[i*r.k+j])
			v, w := 0, 0
			if i+h < r.m {
				v = int(r.a[(i+h)*r.k+j])
			}
			if i+2*h < r.m {
				w = int(r.a[(i+2*h)*r.k+j])
			}
			p.left[i*r.k+j] = float32(a + b*(v+b*w))
			aux[j] += float32(scale * (a + modulus*v))
		}
	}
}

// d is the remaining discrepancy in the second linear form. If the
// currently decoded digit is r, then x = r-incoming+b*q and also
// x = r+d (mod m). Here b is its own inverse modulo m in {3,4,6}.
func (p *checkRows) correct(r *rowData, j, row, col, b, old, d, incoming int, st *checkStats) (x, q int) {
	q = ((d + incoming) % p.mod) * b % p.mod
	x = centeredOdd(old-incoming+b*q, b*p.mod)
	if oddAbs(x)+p.weight[row] >= b*p.mod {
		st.dots++
		x = 0
		if row < r.m {
			for k, a := range r.a[row*r.k:][:r.k] {
				x += int(a) * int(r.b[j][k*r.n+col])
			}
		}
	}
	q = (x - old + incoming) / b
	return
}

func (p *checkRows) peel(r *rowData, dst []float32, j, start, end, col, delta int, st *checkStats) {
	st.suspect++
	size := p.height * p.n
	for i := start; i < end && delta != 0; i++ {
		at := i*p.n + col
		x, y := int(dst[at]), int(dst[at+size])
		b := p.base[i]
		low, q := p.correct(r, j, i, col, b, x, delta, 0, st)
		delta = (delta - (low - x)) / p.mod
		mid, s := p.correct(r, j, i+p.height, col, b, y, delta, q, st)
		delta = (delta - (mid - y)) / p.mod
		if low != x || mid != y {
			st.changed++
			dst[at], dst[at+size] = float32(low), float32(mid)
			dst[at+2*size] -= float32(s)
		}
	}
	if delta != 0 {
		panic("inconsistent auxiliary row")
	}
}
