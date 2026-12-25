//go:build !purego && ((chainbench && arm64) || (armprobe && arm && arm.6))

package blockdot

import (
	"math"
	"unsafe"
)

// Ones4 is the cheap binary CSR control. Each row has a count, followed
// logically by column indices. No values, row modes or right tables.
type Ones4 struct {
	k     int
	cols  []uint16
	sizes []uint32
}

// TryOnes4 recognizes the unweighted, one-segment case only.
func TryOnes4(a []int8, m, k int) *Ones4 {
	if !panelShape(m, k) || k > csrWidth || len(a)/k != m || len(a)%k != 0 || len(a) > (math.MaxInt-m*4)/2 {
		return nil
	}
	n := 0
	for _, v := range a {
		if uint8(v) > 1 {
			return nil
		}
		n += int(v)
	}
	p := &Ones4{k: k, cols: make([]uint16, n), sizes: make([]uint32, m)}
	n = 0
	for i := range m {
		prev := n
		for j, v := range a[i*k : (i+1)*k] {
			if v != 0 {
				p.cols[n] = uint16(j)
				n++
			}
		}
		p.sizes[i] = uint32(n - prev)
	}
	return p
}
func (p *Ones4) Bytes() int    { return 2*len(p.cols) + 4*len(p.sizes) }
func (p *Ones4) WorkLen4() int { return 0 }

//go:noescape
func unitRows4(b *int8, dst *int32, col *uint16, sizes *uint32, m int)

func (p *Ones4) Mul4(dst []int32, b []int8, _ []uint32) error {
	if p == nil || p.k <= 0 || len(b) != p.k*4 || len(dst) != 4*len(p.sizes) {
		return ErrShape
	}
	if !modalFastOK(b) {
		at := 0
		for i, n := range p.sizes {
			var sums lanes
			for _, c := range p.cols[at : at+int(n)] {
				for d, v := range b[4*int(c) : 4*int(c)+4] {
					sums[d] += int32(v)
				}
			}
			sums.put(dst, i)
			at += int(n)
		}
		return nil
	}
	unitRows4(&b[0], &dst[0], unsafe.SliceData(p.cols), &p.sizes[0], len(p.sizes))
	return nil
}
