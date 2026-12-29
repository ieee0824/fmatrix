package tritcarry

import (
	"math"

	"fmatrix/internal/tritvector"
)

// NinePlan stores nine trits per pair of bytes for one, two or four
// right columns. It owns the packed data and can be reused concurrently
// with disjoint output and scratch buffers.
type NinePlan struct {
	m, k int
	data []int8
	last []*tritvector.Plan
}

// PackNine takes an m×k row-major ternary left operand. Full groups of
// 18 rows use the same representation for all right widths. The tail
// stores exactly two bits per trit; there are no replicated rows.
func PackNine(a []int8, m, k int) (*NinePlan, error) {
	if m < 1 || k < 128 || k > MaxInner || k%128 != 0 || m > math.MaxInt/k || len(a) != m*k {
		return nil, ErrShape
	}
	bulk := m / 18 * 18
	p := &NinePlan{m: m, k: k, data: make([]int8, bulk/9*2*k)}
	if bulk != 0 && !packNine(p.data, a[:bulk*k:bulk*k], bulk, k) {
		return nil, ErrTrit
	}
	if rem := m - bulk; rem != 0 {
		p.last = make([]*tritvector.Plan, k/128)
		var buf [17 * 128]int8
		for j := range p.last {
			for row := range rem {
				at := (bulk+row)*k + j*128
				copy(buf[row*128:row*128+128], a[at:at+128])
			}
			q, err := tritvector.Pack(buf[:128*rem], rem, 2048)
			if err != nil {
				return nil, err
			}
			p.last[j] = q
		}
	}
	return p, nil
}

func (p *NinePlan) Bytes() int {
	n := len(p.data)
	for _, q := range p.last {
		n += q.Bytes()
	}
	return n
}
func (p *NinePlan) BackingBytes() int {
	n := cap(p.data)
	for _, q := range p.last {
		n += q.BackingBytes()
	}
	return n
}
func (p *NinePlan) WorkLen(n int) int {
	if p == nil || p.m < 18 || n != 4 {
		return 0
	}
	return n * p.k
}

// Mul overwrites disjoint row-major output. Widths one and two use
// a raw right and can share it across 18 or 36 rows. Width four uses
// 18 rows and WorkLen(4) bytes of scratch, including the current right
// permutation on every call.
func (p *NinePlan) Mul(dst []int32, b []int8, n, rows int, w []int8) error {
	if p == nil || p.m < 1 || p.k < 128 || (n != 1 && n != 2 && n != 4) ||
		(rows != 18 && (rows != 36 || n == 4)) || len(dst) != p.m*n || len(b) != p.k*n || len(w) < p.WorkLen(n) {
		return ErrShape
	}
	bulk := p.m / 18 * 18
	if bulk != 0 {
		out := dst[: bulk*n : bulk*n]
		right := b[:len(b):len(b)]
		var ok bool
		if n == 4 {
			right = w[: n*p.k : n*p.k]
			if !wideRight(right, b, p.k, 4) {
				rightGo(right, b, p.k, 4)
			}
			ok = wideNine(out, p.data, right, bulk, p.k)
		} else {
			ok = streamNine(out, p.data, right, bulk, p.k, n, rows)
		}
		if !ok {
			mulNineGo(out, p.data, right, bulk, p.k, n)
		}
	}
	if bulk == p.m {
		return nil
	}
	return p.remainder(dst[bulk*n:], b, n)
}

// For each group, P and Q are interleaved at 16-byte boundaries.
// The low and high 8 bytes of a vector contain alternating rows.
func packNineGo(dst, a []int8, m, k int) bool {
	for i := 0; i < m; i += 18 {
		for t := range k {
			for r := range 2 {
				var x [9]int8
				for j := range x {
					v := a[(i+2*j+r)*k+t]
					if v < -1 || v > 1 {
						return false
					}
					x[j] = v
				}
				at := i/18*4*k + (t/8)*32 + r*8 + t%8
				dst[at], dst[at+16] = encodeNine(x)
			}
		}
	}
	return true
}

func encodeNine(x [9]int8) (int8, int8) {
	p := x[0] - 3*x[1] - 9*x[2] - 64*x[3] + 18*x[8]
	q := 2*x[4] - 10*x[5] - 28*x[6] - 86*x[7] + x[8]
	return p, q
}

// The bit with weight 128 in U is toggled exactly when the shared
// trit is nonzero. U-I therefore has the sign and value of 128*t
// without checking the sign of Q.
func projectNine(p, q int8) [9]int8 {
	u := 4 * p
	return [9]int8{p, q, u, 28 * p, 84 * p, 3 * q, 9 * q, 27 * q, u ^ (q << 7)}
}

func recoverNine(z [9]int32) [9]int32 {
	p, q, u, v, w, r, s, h, i := z[0], z[1], z[2], z[3], z[4], z[5], z[6], z[7], z[8]
	delta := u - i
	// Products and additions wrap modulo 2^32. Only the numerators
	// just before the final exact shifts need to be in signed range.
	return [9]int32{
		(3*w + u) >> 8, (w - 3*v) >> 8, (v - 3*u - 4*i) >> 8, (u - 4*p) >> 8,
		(r - q - s + 5*h - delta) >> 8, (h - 3*s) >> 8, (s - 3*r) >> 8, (r - 3*q) >> 8, delta >> 7,
	}
}

// The four-column path reads the same packed right as wideRight.
// For one and two columns b is the original row-major right.
func mulNineGo(dst []int32, z, b []int8, m, k, n int) {
	for i := 0; i < m; i += 18 {
		for r := range 2 {
			var acc [4][9]int32
			for t := range k {
				off := i/18*4*k + (t/8)*32 + r*8 + t%8
				y := projectNine(z[off], z[off+16])
				for j := range n {
					at := t*n + j
					if n == 4 {
						at = t/8*32 + 8*j + t%8
					}
					v := int32(b[at])
					for h, a := range y {
						acc[j][h] += int32(a) * v
					}
				}
			}
			for j := range n {
				for h, v := range recoverNine(acc[j]) {
					dst[(i+2*h+r)*n+j] = v
				}
			}
		}
	}
}
func (p *NinePlan) remainder(dst []int32, b []int8, n int) error {
	var extra [17 * 4]int32
	for j, q := range p.last {
		out := dst
		if j != 0 {
			out = extra[:len(dst)]
		}
		r := b[n*128*j : n*128*(j+1)]
		var err error
		switch n {
		case 1:
			err = q.Mul1(out, r)
		case 2:
			err = q.Mul2(out, r)
		case 4:
			err = q.Mul4(out, r, nil)
		}
		if err != nil {
			return err
		}
		if j != 0 {
			for i, v := range out {
				dst[i] += v
			}
		}
	}
	return nil
}
