//go:build chainbench && !purego

package blockdot

import (
	"golang.org/x/sys/cpu"
	"math"
	"unsafe"
)

// CSR3 separates indices and values. One unsigned 16-bit index and
// one signed byte per nonzero. Each row segment ends at a 32-bit count.
type CSR3 struct {
	m, k int
	col  []uint16
	val  []int8
	ends []uint32
}

func PackCSR3(src []int8, m, k int) (*CSR3, error) {
	if !cpu.ARM64.HasASIMDDP || !panelShape(m, k) || k > math.MaxInt32/(128*128) ||
		len(src)/k != m || len(src)%k != 0 || uint64(len(src)) > math.MaxUint32 {
		return nil, ErrShape
	}
	n, g := countNonzero(src), 1+(k-1)/csrWidth
	p := &CSR3{m: m, k: k, col: make([]uint16, n), val: make([]int8, n), ends: make([]uint32, m*g)}
	at := 0
	for i := range m {
		row := src[i*k : (i+1)*k]
		for h := range g {
			for j, v := range row[h*csrWidth : min(k, (h+1)*csrWidth)] {
				if v != 0 {
					p.col[at] = uint16(j)
					p.val[at] = v
					at++
				}
			}
			p.ends[i*g+h] = uint32(at)
		}
	}
	return p, nil
}

func (p *CSR3) Bytes() int { return 4*len(p.ends) + 2*len(p.col) + len(p.val) }

//go:noescape
func dotCSR3Rows4(b *int8, dst *int32, col *uint16, val *int8, ends *uint32, m, segments int)

func (p *CSR3) Mul4(dst []int32, b []int8) error {
	if p == nil || p.m == 0 || len(dst) != 4*p.m || len(b) != 4*p.k {
		return ErrShape
	}
	dotCSR3Rows4(&b[0], &dst[0], unsafe.SliceData(p.col), unsafe.SliceData(p.val), &p.ends[0], p.m, len(p.ends)/p.m)
	return nil
}
