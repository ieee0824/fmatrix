package main

import "fmatrix/internal/tritmeta"

// Swap the first D trits with the first column of the final D rows.
// All data outside the two affected sets keep their ordinary addresses.
// At run time only the prefix and the first byte of each affected
// row need to be restored before reading the ordinary row panels.
type leanColumnBlock struct {
	plan          *tritmeta.Maximum
	first, stride int
	patch         [5 * tritmeta.MaxBytes]byte
}

func newLeanColumn(k, n int) *leanColumnBlock {
	if k < 512 || n < 10 || n%5 != 0 {
		return nil
	}
	v := tritmeta.NewMaximum(k)
	at := (k - 5*v.Bytes()) * (n / 5)
	if at < v.Bytes() {
		return nil
	}
	return &leanColumnBlock{plan: v, first: at, stride: n / 5}
}
func (p *leanColumnBlock) mark(src []byte, maximum int) []byte {
	n := p.plan.Bytes()
	dst := append([]byte(nil), src...)
	for i := range n {
		a, b, w := src[i], byte(0), byte(1)
		for j := range 5 {
			pos := p.first + (5*i+j)*p.stride
			x := src[pos]
			b += w * (x % 3)
			dst[pos] = x/3*3 + a%3
			w *= 3
			a /= 3
		}
		dst[i] = b
	}
	p.plan.Pack(dst, dst, maximum)
	return dst
}
func (p *leanColumnBlock) read(b *leanSource) int {
	n := p.plan.Bytes()
	b.prefix, b.first, b.stride = n, p.first, p.stride
	b.patch = p.patch[:5*n]
	maximum := p.plan.Unpack(b.head[:], b.data)
	for i := range n {
		a, c, w := b.head[i], byte(0), byte(1)
		for j := range 5 {
			pos := 5*i + j
			x := b.data[p.first+pos*p.stride]
			c += w * (x % 3)
			b.patch[pos] = x/3*3 + a%3
			w *= 3
			a /= 3
		}
		b.head[i] = c
	}
	return maximum
}
