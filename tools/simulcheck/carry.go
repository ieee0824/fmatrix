package main

// A packet shares one b across several three-row products. If the
// decoded low and middle are r,s, the true ones are r+b*a, s-a+b*c.
// Accumulate a and c in base m in signed integers A,C with magnitude <T.
// One extra row computes a second observation of the middle minus u*low.
// Its discrepancy is b*C-(b*u+1)*A. With b*u+1 >= T, zero is conclusive.
type carryPacket struct {
	first, count, b, m, t, u int
}

type carryRows struct {
	h                     int
	weight, base          []int
	packets               []carryPacket
	left, product, verify []float32
}

type carryStats struct {
	suspect, changed, dots, ambiguous int
}

func (r *rowData) carryRows() *carryRows {
	h := (r.m + 2) / 3
	p := &carryRows{h: h, weight: make([]int, 3*h), base: make([]int, h), packets: make([]carryPacket, 0, h),
		left: make([]float32, 2*h*r.k), product: make([]float32, 2*h*r.n), verify: make([]float32, r.n)}
	p.pack(r)
	return p
}

// Use a conservative cap on powers to make every index, intermediate
// product and correction fit signed 32-bit ints, even on ARMv6.
func (p *carryRows) candidate(first, count int) (carryPacket, bool) {
	h, b := p.h, 255
	for i := first; i < first+count; i++ {
		b = min(b, p.base[i])
	}
	bound := b/2 + 4
	m := 2
	for i := first; i < first+count; i++ {
		a := (p.weight[i] + bound) / b
		c := (p.weight[i+h] + bound + a) / b
		m = max(m, a+1, c+1)
	}
	t := 1
	for range count {
		t *= m
		if t > 32768 {
			return carryPacket{}, false
		}
	}
	u := (t - 1 + b - 1) / b
	// The provisional check value is evaluated in single precision.
	// Test the bound by division before multiplying the factors.
	if (t-1)/(m-1) > (1<<24)/(bound*(u+1)) {
		return carryPacket{}, false
	}
	return carryPacket{first, count, b, m, t, u}, true
}

// Form the auxiliary row as integers first. Cancellations at the same
// inner position are safe BEFORE the right-hand side is read. Once the
// row is formed its exact l1 norm bounds any partial sum of its dot.
func (pk carryPacket) auxiliary(dst []float32, r *rowData, h int) bool {
	budget := 1 << 24
	for j := range r.k {
		v := 0
		for i := pk.first + pk.count - 1; i >= pk.first; i-- {
			x := int(r.a[i*r.k+j])
			y := 0
			if i+h < r.m {
				y = int(r.a[(i+h)*r.k+j])
			}
			v = v*pk.m + (y - pk.u*x)
		}
		budget -= oddAbs(v)
		if budget < 0 {
			return false
		}
		dst[j] = float32(v)
	}
	return true
}

func (p *carryRows) pack(r *rowData) {
	if r.m < 1 || r.k < 1 || r.k > 2047 || r.n < 1 || p.h != (r.m+2)/3 {
		panic("carry shape")
	}
	h := p.h
	clear(p.weight)
	for i := range r.m {
		weight := 0
		for _, x := range r.a[i*r.k:][:r.k] {
			weight += int(x & 1)
		}
		p.weight[i] = weight
	}
	for i := range h {
		p.base[i] = energyBase(p.weight[i], p.weight[i+h], p.weight[i+2*h])
	}
	p.packets = p.packets[:0]
	// Greedily take the longest admissible prefix of up to twelve
	// triples. This is a fixed planning rule, not a claim of optimality.
	for first := 0; first < h; {
		pos := (h + len(p.packets)) * r.k
		var pk carryPacket
		for count := min(h-first, 12); count >= 1; count-- {
			next, ok := p.candidate(first, count)
			if ok && next.auxiliary(p.left[pos:][:r.k], r, h) {
				pk = next
				break
			}
		}
		if pk.count == 0 {
			panic("one triple must fit")
		}
		p.packets = append(p.packets, pk)
		for i := first; i < first+pk.count; i++ {
			for j := range r.k {
				v := int(r.a[i*r.k+j])
				if i+h < r.m {
					v += pk.b * int(r.a[(i+h)*r.k+j])
				}
				if i+2*h < r.m {
					v += pk.b * pk.b * int(r.a[(i+2*h)*r.k+j])
				}
				p.left[i*r.k+j] = float32(v)
			}
		}
		first += pk.count
	}
}

// Without changing a single group boundary, spend slack in the check
// row to make the aggregate C unique, i.e. P >= 2*T-1. A failed trial
// may have written a prefix, so restore the original row in that case.
func (p *carryRows) widen(r *rowData) (changed int) {
	for j, old := range p.packets {
		next := old
		next.u = (2*(old.t-1) + old.b - 1) / old.b
		if next.u <= old.u || (old.t-1)/(old.m-1) > (1<<24)/((old.b/2+4)*(next.u+1)) {
			continue
		}
		row := p.left[(p.h+j)*r.k:][:r.k]
		if next.auxiliary(row, r, p.h) {
			p.packets[j] = next
			changed++
		} else if !old.auxiliary(row, r, p.h) {
			panic("failed to restore original carry check")
		}
	}
	return changed
}

func carryDot(r *rowData, j, row, col int, st *carryStats) int {
	if row >= r.m {
		return 0
	}
	st.dots++
	x := 0
	for k, a := range r.a[row*r.k:][:r.k] {
		x += int(a) * int(r.b[j][k*r.n+col])
	}
	return x
}

func (p *carryRows) digit(r *rowData, j, row, col, z, mod int, st *carryStats) int {
	v := centeredOdd(z, mod)
	if oddAbs(v)+p.weight[row] < mod {
		return v
	}
	return carryDot(r, j, row, col, st)
}

// Recover the two carry sums. C = -u*delta (mod P), P=b*u+1.
// There are at most two possible C. If both fit, the first two
// true digits select one since (A,C) differ by (b,P) and gcd(b,P)=1.
func (pk carryPacket) totals(delta int) (a, c int, both bool) {
	p := pk.b*pk.u + 1
	c = (-pk.u * (delta % p)) % p
	if c < 0 {
		c += p
	}
	a = (pk.b*c - delta) / p
	valid := func(x, y int) bool { return oddAbs(x) < pk.t && oddAbs(y) < pk.t }
	if valid(a, c) {
		return a, c, valid(a-pk.b, c-p)
	}
	a, c = a-pk.b, c-p
	if !valid(a, c) {
		panic("invalid carry sums")
	}
	return a, c, false
}

func (p *carryRows) repair(r *rowData, pk carryPacket, dst []float32, j, col, delta int, st *carryStats) {
	st.suspect++
	a, c, both := pk.totals(delta)
	size := p.h * r.n
	mod := pk.b * pk.m
	for i := pk.first; i < pk.first+pk.count && (a != 0 || c != 0); i++ {
		idx := i*r.n + col
		lo, mid := int(dst[idx]), int(dst[idx+size])
		var x, y, ca, cc int
		if both {
			st.ambiguous++
			x = carryDot(r, j, i, col, st)
			y = carryDot(r, j, i+p.h, col, st)
			ca = (x - lo) / pk.b
			cc = (y - mid + ca) / pk.b
			if (a-ca)%pk.m != 0 || (c-cc)%pk.m != 0 {
				a -= pk.b
				c -= pk.b*pk.u + 1
			}
			both = false
		} else {
			x = p.digit(r, j, i, col, lo+pk.b*(a%pk.m), mod, st)
			ca = (x - lo) / pk.b
			y = p.digit(r, j, i+p.h, col, mid-ca+pk.b*(c%pk.m), mod, st)
			cc = (y - mid + ca) / pk.b
		}
		if (a-ca)%pk.m != 0 || (c-cc)%pk.m != 0 {
			panic("invalid carry digit")
		}
		a, c = (a-ca)/pk.m, (c-cc)/pk.m
		if x != lo || y != mid {
			st.changed++
			dst[idx], dst[idx+size] = float32(x), float32(y)
			dst[idx+2*size] -= float32(cc)
		}
	}
	if a != 0 || c != 0 {
		panic("unresolved carry")
	}
}
