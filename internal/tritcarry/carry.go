// Package tritcarry stores five signed ternary rows at a time in
// one byte per inner position and defers all five carry calculations.
package tritcarry

import (
	"math"

	"fmatrix/internal/tritvector"
)

var (
	ErrShape = tritvector.ErrShape
	ErrTrit  = tritvector.ErrTrit
)

// MaxInner also guarantees that the scaled answer 256*Y fits in int32.
const MaxInner = 65408

type Plan struct {
	m, k int
	data []int8
	last []*tritvector.Plan
}

// Pack takes a row-major ternary matrix. Ten consecutive rows produce
// two signed bytes per column. At most nine residual rows are kept in
// ordinary two-bit panels. No input aliases the resulting storage.
func Pack(a []int8, m, k int) (*Plan, error) {
	return packPlan(a, m, k, Six, false)
}

func packPlan(a []int8, m, k int, code WideCode, overlap bool) (*Plan, error) {
	if m < 1 || k < 128 || k > MaxInner || k%128 != 0 || m > math.MaxInt/k || len(a) != m*k || (code > Half84 && code != Lookup28 && code != Shift28) {
		return nil, ErrShape
	}
	bulk := m / 10 * 10
	size := bulk / 5 * k
	overlap = overlap && bulk >= 10 && m-bulk >= 8
	extra := 0
	if overlap {
		extra = 2 * k
	}
	p := &Plan{m: m, k: k, data: make([]int8, size+extra)}
	if bulk != 0 && !code.encode(p.data[:size:size], a[:bulk*k:bulk*k], bulk, k) {
		return nil, ErrTrit
	}
	if overlap {
		if !code.encode(p.data[size:], a[(m-10)*k:], 10, k) {
			return nil, ErrTrit
		}
		return p, nil
	}
	if rem := m - bulk; rem > 0 {
		p.last = make([]*tritvector.Plan, k/128)
		var buf [9 * 128]int8
		for j := range p.last {
			for row := range rem {
				at := (row+bulk)*k + 128*j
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

// encode stores the negative of the nearest balanced code. Negating
// changes the final 3*U[j]-U[j+1] to a multiply-subtract with U[j+1]
// as the destination. Floor division is on a nonnegative argument.
func encode(x int) int8 { return int8(127 - (256*(x+121)+6)/243) }

func packGo(dst, a []int8, m, k int) bool {
	for i := 0; i < m; i += 10 {
		for t := range k {
			for r := range 2 {
				x := 0
				for d := range 5 {
					v := a[(i+2*d+r)*k+t]
					if uint8(v+1) > 2 {
						return false
					}
					x = 3*x + int(v)
				}
				dst[(i/10)*2*k+16*(t/8)+8*r+t%8] = encode(x)
			}
		}
	}
	return true
}

func (p *Plan) Bytes() int {
	n := len(p.data)
	for _, q := range p.last {
		n += q.Bytes()
	}
	return n
}
func (p *Plan) BackingBytes() int {
	n := cap(p.data)
	for _, q := range p.last {
		n += q.BackingBytes()
	}
	return n
}
func (p *Plan) WorkLen2() int {
	if p.m < 10 {
		return 0
	}
	return 2 * p.k
}
func (p *Plan) WorkLen4() int {
	if p.m < 10 {
		return 0
	}
	return 4 * p.k
}

func (p *Plan) Mul1(dst []int32, b []int8) error    { return p.mul(dst, b, nil, 1) }
func (p *Plan) Mul2(dst []int32, b, w []int8) error { return p.mul(dst, b, w, 2) }
func (p *Plan) Mul4(dst []int32, b, w []int8) error { return p.mul(dst, b, w, 4) }

func (p *Plan) mul(dst []int32, b, w []int8, n int) error {
	if p == nil || p.m < 1 || p.k < 128 || len(dst) != p.m*n || len(b) != p.k*n ||
		n > 1 && p.m >= 10 && len(w) < p.k*n {
		return ErrShape
	}
	bulk := p.m / 10 * 10
	if bulk > 0 {
		out := dst[: bulk*n : bulk*n]
		ok := false
		if n == 1 {
			ok = dotBlocks(out, p.data, b, bulk, p.k)
		} else {
			ok = mmBlocks(out, p.data, b, w[:n*p.k], bulk, p.k, n)
		}
		if !ok {
			mulGo(out, p.data, b, bulk, p.k, n)
		}
	}
	if bulk == p.m {
		return nil
	}
	return p.remainder(dst[bulk*n:], b, n)
}

func (p *Plan) remainder(dst []int32, b []int8, n int) error {
	var extra [9 * 4]int32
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

func mulGo(dst []int32, z, b []int8, m, k, n int) {
	for i := 0; i < m; i += 10 {
		for r := range 2 {
			var acc [6][4]int32
			for t := range k {
				q := z[(i/10)*2*k+16*(t/8)+8*r+t%8]
				for j := range 6 {
					for h := range n {
						acc[j][h] += int32(q) * int32(b[t*n+h])
					}
					q *= 3
				}
			}
			for j := range 5 {
				for h := range n {
					dst[(i+2*j+r)*n+h] = (acc[j+1][h] - 3*acc[j][h]) >> 8
				}
			}
		}
	}
}
