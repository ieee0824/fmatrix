package trittail

import "unsafe"

// PackDirect keeps the same Plan API as Pack, always using independent
// signed two-bit digits. Both Mul1 and Mul4 then need zero work words.
func PackDirect(a []int8, m, k, tableBytes int) (*Plan, error) {
	if m < 1 || m > 4096 || k < 1 || k > 127 || len(a) != m*k || tableBytes != 2048 && tableBytes != 4096 {
		return nil, ErrShape
	}
	l, _ := candidate(m, k, tableBytes, direct)
	return pack(a, m, k, l)
}

// WorkLen1 returns uint32 words. One result column uses one signed
// halfword per slot. The last word may have one unused half.
func (p *Plan) WorkLen1() int { return (p.slots + 1) / 2 }

// Mul1 overwrites m results using the *same* left bytes as Mul4.
// dst, b and work must not overlap. WorkLen4 words are always sufficient.
func (p *Plan) Mul1(dst []int32, b []int8, work []uint32) error {
	if p == nil || p.m < 1 || len(dst) != p.m || len(b) != p.k || len(work) < p.WorkLen1() {
		return ErrShape
	}
	if p.short(dst, b, 1) {
		return nil
	}
	if p.mode == direct {
		directOne(dst, p.data, b, p.m, p.k)
		return nil
	}
	// The caller owns a nonempty, word-aligned pointer-free array.
	// Its first 2*slots bytes suffice; native endianness on both sides.
	table := unsafe.Slice((*int16)(unsafe.Pointer(&work[0])), p.slots)
	p.stagedOne(dst, b, table)
	return nil
}

func oneScalar(dst []int32, data []byte, b []int8, m, k int) {
	stride := (k + 3) / 4
	for i := range m {
		row := data[i*stride : (i+1)*stride]
		var v int32
		for j, x := range b {
			c := int8(row[j>>2]<<(6-2*(j&3))) >> 6
			v += int32(c) * int32(x)
		}
		dst[i] = v
	}
}

func fillOne(w []int16, b []int8, binary, share bool) {
	if !share {
		w[0] = 0
	}
	n := 1
	for _, x := range b {
		d := int16(x)
		if binary {
			for j := range n {
				w[n+j] = w[j] + d
			}
			n *= 2
		} else {
			for j := range n {
				old := w[j]
				w[n+j] = old + d
				w[2*n+j] = old - d
			}
			n *= 3
		}
	}
}

func (p *Plan) onePortable(dst []int32, b []int8, w []int16) {
	for start := 0; start < p.groups; {
		n, mixed := p.pass(start)
		t, extra := n, 0
		if p.mode == masks {
			for j := range n {
				at := 4 * (start + j)
				fillOne(w[16*j:], b[at:min(at+4, p.k)], true, false)
			}
		} else {
			if mixed {
				t--
			}
			for j := t - 1; j >= 0; j-- {
				at := (start + j) * p.width
				fillOne(w[base(p.mode, j):], b[at:min(at+p.width, p.k)], false, false)
			}
			if mixed {
				extra = base(p.mode, t-1) + powers[p.width] - 1
				fillOne(w[extra:], b[(start+t)*p.width:], true, true)
			}
		}
		at := start * p.m
		for i := range p.m {
			row := p.data[at : at+n]
			at += n
			z := int32(0)
			if start > 0 {
				z = dst[i]
			}
			if p.mode == masks {
				for j, q := range row {
					z += int32(w[16*j+int(q&15)] - w[16*j+int(q>>4)])
				}
			} else {
				for j, q := range row[:t] {
					off := 241 * (j / 3)
					if p.mode == five {
						off = 243 * j
					}
					z += int32(w[off+int(q)])
				}
				if mixed {
					q := row[t]
					z += int32(w[extra+int(q&15)] - w[extra+int(q>>4)])
				}
			}
			dst[i] = z
		}
		start += n
	}
}
