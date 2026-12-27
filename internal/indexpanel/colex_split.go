//go:build !armprobe || colexprobe

package indexpanel

import "math/bits"

// PackBinaryHalves is a two-table comparator for arbitrary binary rows,
// with no order, degree, or completeness constraint. Both lookup IDs fit
// in 16 bits, even after shifting the high table past the low table.
func PackBinaryHalves(left []int8, m, n int) (*ColexPlan, error) {
	if n < 2 || n > colexLimit || m <= 0 || m > len(left)/n || len(left) != m*n || m > int(^uint(0)>>1)/16 {
		return nil, ErrShape
	}
	l := n / 2
	p := &ColexPlan{m: m, n: n, split: l, mode: ColexLookup, slots: 1<<l + 1<<(n-l), lookup: make([]uint32, m)}
	for i := range m {
		var z uint32
		for j, v := range left[i*n : (i+1)*n] {
			if uint8(v) > 1 {
				return nil, ErrShape
			}
			z |= uint32(v) << j
		}
		p.lookup[i] = z&(1<<l-1) | (z>>l+1<<l)<<16
	}
	return p, nil
}

// Split the order at column p. Each fixed high mask owns one
// contiguous slice of all low subsets of the complementary weight.
// For p<=13 a start fits 13 bits and C(p,k)<=1716 fits 11 bits.
func (p *ColexPlan) splitTables() {
	n, a := p.n, p.a
	l := n / 2
	switch p.mode {
	case ColexShort:
		l = max(1, l-2)
	case ColexLong:
		l = min(n-1, l+2)
	}
	p.split = l
	q := n - l
	if p.mode == ColexLookup {
		p.slots = 1<<l + 1<<q
		p.lookup = make([]uint32, p.m)
		z := uint32(1)<<a - 1
		for i := range p.lookup {
			p.lookup[i] = z&(1<<l-1) | (z>>l+1<<l)<<16
			z = colexNext(z)
		}
		return
	}
	var start, length [colexLimit/2 + 1]int
	at := 1
	length[0] = 1
	for k := 1; k <= min(l, a); k++ {
		start[k] = at
		length[k] = colexBinomial(l, k)
		for x := k - 1; x < l; x++ {
			c := colexBinomial(x, k-1)
			p.low = append(p.low, uint32(start[k-1]|c<<13|x<<24))
			at += c
		}
	}
	p.slots = at + min(q, a) + 1
	// In increasing high-mask order the parent obtained by deleting the
	// lowest set bit is the latest mask of cardinality j-1. Keep only
	// those partial sums on a stack, including the empty root.
	for z := uint32(0); z < 1<<q; z++ {
		j := bits.OnesCount32(z)
		if j > a {
			continue
		}
		k := a - j
		x := bits.TrailingZeros32(z) & 15
		p.high = append(p.high, uint32(start[k])|uint32(length[k])<<13|uint32(j)<<24|uint32(x)<<28)
	}
}

func colexRead(w []uint32, i int) (v [4]int32) {
	q := (*[2]uint32)(w[2*i:])
	return [4]int32{int32(int16(q[0])), int32(q[0]) >> 16, int32(int16(q[1])), int32(q[1]) >> 16}
}

func colexWrite(w []uint32, i int, v [4]int32) {
	q := (*[2]uint32)(w[2*i:])
	q[0] = uint32(uint16(v[0])) | uint32(v[1])<<16
	q[1] = uint32(uint16(v[2])) | uint32(v[3])<<16
}

func colexExtend(w []uint32, at, src, count int, b []int8, x int) {
	row := (*[4]int8)(b[4*x:])
	for i := range count {
		v := colexRead(w, src+i)
		for j := range 4 {
			v[j] += int32(row[j])
		}
		colexWrite(w, at+i, v)
	}
}

func (p *ColexPlan) cross(dst []int32, b []int8, w []uint32, native bool) {
	if native && p.nativeCross(dst, b, w) {
		return
	}
	l, q := p.split, p.n-p.split
	if p.mode == ColexLookup {
		for _, part := range [2][3]int{{0, 0, l}, {1 << l, l, q}} {
			offset, col, width := part[0], part[1], part[2]
			colexWrite(w, offset, [4]int32{})
			for i := range width {
				colexExtend(w, offset+1<<i, offset, 1<<i, b, col+i)
			}
		}
		for i, word := range p.lookup {
			a, c := colexRead(w, int(word&65535)), colexRead(w, int(word>>16))
			out := (*[4]int32)(dst[4*i:])
			for j := range 4 {
				out[j] = a[j] + c[j]
			}
		}
		return
	}
	colexWrite(w, 0, [4]int32{})
	at := 1
	for _, op := range p.low {
		c := int(op >> 13 & 2047)
		colexExtend(w, at, int(op&8191), c, b, int(op>>24))
		at += c
	}
	stack := at
	colexWrite(w, stack, [4]int32{})
	at = 0
	for _, op := range p.high {
		level := int(op >> 24 & 15)
		if level != 0 {
			colexExtend(w, stack+level, stack+level-1, 1, b, l+int(op>>28))
		}
		high := colexRead(w, stack+level)
		for i := range int(op >> 13 & 2047) {
			low := colexRead(w, int(op&8191)+i)
			out := (*[4]int32)(dst[at:])
			for j := range 4 {
				out[j] = low[j] + high[j]
			}
			at += 4
		}
	}
}
