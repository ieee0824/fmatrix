package main

// Each lane checks a different group. For q check columns, lane c
// handles c,c+q,c+2q,... in EACH of three output planes. A short last
// stripe is zero-extended algebraically, with no output padding.
type stripePlan struct {
	h, q, width, peak       int
	packet                  carryPacket
	weight                  []int
	packed, scratch, verify []float32
}

// overall sets the largest group size. Requiring the same power and
// multiplier for every lane avoids moving individual output columns.
// Try a unique aggregate first at every width.
func (r *rowData) stripe(j, overall int) *stripePlan {
	if r.k < 1 || r.k > 2047 || r.m < 1 || r.n < 1 || overall < 3 || overall > 12 {
		panic("stripe shape")
	}
	p := &stripePlan{h: r.n / 3, weight: make([]int, r.n)}
	if r.n%3 != 0 || p.h < 3 {
		return p
	}
	h, n, k := p.h, r.n, r.k
	src := r.b[j]
	for l := range k {
		for i, v := range src[l*n:][:n] {
			p.weight[i] += int(v & 1)
		}
	}
	b := 255
	for i := range h {
		b = min(b, energyBase(p.weight[i], p.weight[h+i], p.weight[2*h+i]))
	}
	bound, m := b/2+4, 2
	for i := range h {
		a := (p.weight[i] + bound) / b
		c := (p.weight[h+i] + bound + a) / b
		m = max(m, 1+a, 1+c)
	}
	p.packed = make([]float32, (h+(h+2)/3)*k)
	for g := min(overall, h); g >= 3; g-- {
		q := (h + g - 1) / g
		aligned := (q + 15) &^ 15
		if aligned*(g-1) < h {
			q = aligned
		}
		if q*(g-1) >= h || q > (h+2)/3 {
			continue
		}
		t := 1
		for range g {
			t *= m
			if t > 32768 {
				break
			}
		}
		if t > 32768 {
			continue
		}
		for _, mult := range [2]int{2, 1} {
			u := (mult*(t-1) + b - 1) / b
			if (t-1)/(m-1) > (1<<24)/(bound*(u+1)) {
				continue
			}
			p.q, p.width = q, h+q
			p.packet = carryPacket{0, g, b, m, t, u}
			if !p.pack(src, k, n) {
				continue
			}
			p.scratch = make([]float32, p.width)
			p.verify = make([]float32, q)
			p.packed = p.packed[:p.width*k]
			return p
		}
	}
	// No profitable, exact triple arrangement. The caller runs a folded
	// two-column product, valid up to K=2047.
	return &stripePlan{}
}

func (p *stripePlan) pack(src []int8, k, n int) bool {
	return p.packBounded(src, k, n, nil, make([]int, p.q), 1<<24)
}

// mass is optional for the original pre-certified stripe policy.
func (p *stripePlan) packBounded(src []int8, k, n int, mass, totals []int, cap int) bool {
	h, q, pk := p.h, p.q, p.packet
	clear(mass)
	clear(totals)
	for l := range k {
		w := src[l*n:][:n]
		row := p.packed[l*p.width:][:p.width]
		for i := range h {
			row[i] = float32(int(w[i]) + pk.b*(int(w[i+h])+pk.b*int(w[i+2*h])))
			if mass != nil {
				mass[i] += oddAbs(int(row[i]))
			}
		}
		for c := range q {
			a := 0
			for i := c + (pk.count-1)*q; i >= c; i -= q {
				a *= pk.m
				if i < h {
					a += int(w[i+h]) - pk.u*int(w[i])
				}
			}
			totals[c] += oddAbs(a)
			if totals[c] > cap {
				return false
			}
			row[h+c] = float32(a)
		}
	}
	p.peak = 0
	for _, v := range totals {
		p.peak = max(p.peak, v)
	}
	return true
}

// Recover a single output in the original row-major layout.
func stripeDot(r *rowData, j, row, c int, st *carryStats) int {
	st.dots++
	v := 0
	for l, x := range r.a[row*r.k:][:r.k] {
		v += int(x) * int(r.b[j][l*r.n+c])
	}
	return v
}

func (p *stripePlan) repair(r *rowData, j, row, lane int, out []float32, d int, st *carryStats) {
	st.suspect++
	pk := p.packet
	a, c, both := pk.totals(d)
	mod := pk.b * pk.m
	for i := lane; i < p.h && (a != 0 || c != 0); i += p.q {
		x, y := int(out[i]), int(out[i+p.h])
		vx := centeredOdd(x+pk.b*(a%pk.m), mod)
		if both || oddAbs(vx)+p.weight[i] >= mod {
			vx = stripeDot(r, j, row, i, st)
		}
		ca := (vx - x) / pk.b
		vy := centeredOdd(y-ca+pk.b*(c%pk.m), mod)
		if both || oddAbs(vy)+p.weight[i+p.h] >= mod {
			vy = stripeDot(r, j, row, i+p.h, st)
		}
		cc := (vy - y + ca) / pk.b
		if both {
			st.ambiguous++
			if (a-ca)%pk.m != 0 || (c-cc)%pk.m != 0 {
				a -= pk.b
				c -= pk.b*pk.u + 1
			}
			both = false
		}
		if (a-ca)%pk.m != 0 || (c-cc)%pk.m != 0 {
			panic("bad stripe carry")
		}
		if vx != x || vy != y {
			st.changed++
			out[i], out[i+p.h] = float32(vx), float32(vy)
			out[i+2*p.h] -= float32(cc)
		}
		a, c = (a-ca)/pk.m, (c-cc)/pk.m
	}
	if a != 0 || c != 0 {
		panic("short stripe")
	}
}
