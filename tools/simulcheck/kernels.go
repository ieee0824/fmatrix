package main

import "math/bits"

// Each kernel writes six separate row-major answers. Operands may be
// converted independently ahead of time. Cross-products are always timed.
const count = 6

type six [count][]int8

func transpose(x []int8, n int) []int8 {
	y := make([]int8, n*n)
	for i := range n {
		for j := range n {
			y[j*n+i] = x[i*n+j]
		}
	}
	return y
}

func plain(y []int32, a, bt []int8, n int) {
	for i := range n {
		row := a[i*n:][:n]
		for j := range n {
			col := bt[j*n:][:n]
			var sum int32
			for k, x := range row {
				sum += int32(x) * int32(col[k])
			}
			y[i*n+j] = sum
		}
	}
}

// Fixed shapes 65..128. Present and negative bits occupy two words each.
type signs struct{ present, neg [2]uint64 }

func split(x []int8, n int) []signs {
	if n < 65 || n > 128 {
		panic("two-word control")
	}
	v := make([]signs, n)
	for h, d := range x {
		i, j := h/n, h%n
		b := uint64(1) << (j % 64)
		if d != 0 {
			v[i].present[j/64] |= b
		}
		if d < 0 {
			v[i].neg[j/64] |= b
		}
	}
	return v
}

func binaryDot(y []int32, a, bt []signs, n int) {
	for i, r := range a {
		for j, s := range bt {
			p := r.present[0] & s.present[0]
			q := r.present[1] & s.present[1]
			d := bits.OnesCount64((r.neg[0]^s.neg[0])&p) + bits.OnesCount64((r.neg[1]^s.neg[1])&q)
			y[i*n+j] = int32(bits.OnesCount64(p) + bits.OnesCount64(q) - 2*d)
		}
	}
}

func pack(a, b, c []int8, base int64) []int64 {
	x := make([]int64, len(a))
	for i, v := range a {
		x[i] = int64(v) + base*int64(b[i]) + base*base*base*int64(c[i])
	}
	return x
}

func radix3(y0, y1, y2 []int32, a, bt []int64, n int) {
	for i := range n {
		row := a[i*n:][:n]
		for j := range n {
			col := bt[j*n:][:n]
			var p int64
			for k, x := range row {
				p += x * col[k]
			}
			at := i*n + j
			d := extract(p, n)
			y0[at], y1[at], y2[at] = d[0], d[1], d[2]
		}
	}
}

func extract(p int64, n int) [3]int32 {
	if n <= 127 {
		const bias int64 = (1<<63 - 1) / 511 * 256
		z := p + bias
		return [3]int32{int32(z&511) - 256, int32((z>>18)&511) - 256, int32((z>>54)&511) - 256}
	}
	// In base 513, bias each coefficient by 256, then read 0, 2 and 6.
	const square = 513 * 513
	const sixth = square * square * square
	z := p + (sixth*513-1)/2
	return [3]int32{int32(z%513) - 256, int32((z/square)%513) - 256, int32(z/sixth) - 256}
}

func sums(a []int8, n int) []int32 {
	v := make([]int32, n)
	for i, x := range a {
		v[i/n] += int32(x)
	}
	return v
}

// Store V transposed so h is contiguous. U*B here means elementwise
// products between two independent operands, separately summed by axis.
type panInput struct {
	a, b, u, vt    []int8
	ar, br, uc, vc []int32
}

func preparePan(a, b, u, vt []int8, n int) panInput {
	return panInput{a, b, u, vt, sums(a, n), sums(b, n), sums(transpose(u, n), n), sums(vt, n)}
}

func (p panInput) mul(x, y, work []int32, n int) {
	qr, qc := work[:n], work[n:]
	clear(work)
	for j := range n {
		for h := range n {
			q := int32(p.u[j*n+h]) * int32(p.b[j*n+h])
			qr[j] += q
			qc[h] += q
		}
	}
	for i := range n {
		xr := x[i*n:][:n]
		v := p.vt[i*n:][:n]
		for h := range n {
			xr[h] = -qc[h] - (p.ar[i]+p.uc[h])*int32(v[h])
		}
		for j := range n {
			a := int32(p.a[i*n+j])
			b, u := p.b[j*n:][:n], p.u[j*n:][:n]
			s := -qr[j] - a*(p.br[j]+p.vc[i])
			for h := range n {
				value := (a + int32(u[h])) * (int32(b[h]) + int32(v[h]))
				xr[h] += value
				s += value
			}
			y[j*n+i] = s
		}
	}
}
