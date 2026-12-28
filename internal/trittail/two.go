package trittail

// WorkLen2 reports a 32-bit word per active selector, always enough for
// a pair of signed halfword sums.
func (p *Plan) WorkLen2() int { return p.slots }

// Mul2 computes two consecutive right columns. It writes m pairs directly
// to dst, so the caller never has to interleave two arrays of scalar outputs.
func (p *Plan) Mul2(dst []int32, b []int8, w []uint32) error {
	if p == nil || p.m < 1 || len(dst) != 2*p.m || len(b) != 2*p.k || len(w) < p.WorkLen2() {
		return ErrShape
	}
	if p.short(dst, b, 2) {
		return nil
	}
	if p.mode == direct {
		directTwo(dst, p.data, b, p.m, p.k)
		return nil
	}
	p.stagedTwo(dst, b, w[:p.WorkLen2()])
	return nil
}

func twoScalar(dst []int32, data []byte, b []int8, m, k int) {
	stride := (k + 3) / 4
	for i := range m {
		row := data[i*stride : (i+1)*stride]
		var x, y int32
		for j := range k {
			c := int32(int8(row[j>>2]<<(6-2*(j&3))) >> 6)
			x += c * int32(b[2*j])
			y += c * int32(b[2*j+1])
		}
		dst[2*i], dst[2*i+1] = x, y
	}
}

func fillTwo(w []uint32, b []int8, binary, share bool) {
	if !share {
		w[0] = 0
	}
	n := 1
	for j := 0; j < len(b); j += 2 {
		d := uint32(b[j]) + uint32(b[j+1])<<16
		if binary {
			for i := range n {
				w[n+i] = w[i] + d
			}
			n *= 2
		} else {
			for i := range n {
				old := w[i]
				w[n+i], w[2*n+i] = old+d, old-d
			}
			n *= 3
		}
	}
}

func (p *Plan) twoPortable(dst []int32, b []int8, w []uint32) {
	prev := dst[p.m:]
	for start := 0; start < p.groups; {
		n, mixed := p.pass(start)
		t, extra := n, 0
		if p.mode == masks {
			for j := range n {
				at := 8 * (start + j)
				fillTwo(w[16*j:], b[at:min(at+8, len(b))], true, false)
			}
		} else {
			if mixed {
				t--
			}
			for j := t - 1; j >= 0; j-- {
				at := 2 * (start + j) * p.width
				fillTwo(w[base(p.mode, j):], b[at:min(at+2*p.width, len(b))], false, false)
			}
			if mixed {
				extra = base(p.mode, t-1) + powers[p.width] - 1
				fillTwo(w[extra:], b[2*(start+t)*p.width:], true, true)
			}
		}
		at := start * p.m
		for i := range p.m {
			row := p.data[at : at+n]
			at += n
			z := uint32(0)
			if start > 0 {
				z = uint32(prev[i])
			}
			if p.mode == masks {
				for j, q := range row {
					z += w[16*j+int(q&15)] - w[16*j+int(q>>4)]
				}
			} else {
				for j, q := range row[:t] {
					off := 241 * (j / 3)
					if p.mode == five {
						off = 243 * j
					}
					z += w[off+int(q)]
				}
				if mixed {
					q := row[t]
					z += w[extra+int(q&15)] - w[extra+int(q>>4)]
				}
			}
			if start+n == p.groups {
				z += 0x40004000
				dst[2*i] = int32(uint16(z)) - 16384
				dst[2*i+1] = int32(z>>16) - 16384
			} else {
				prev[i] = int32(z)
			}
		}
		start += n
	}
}
