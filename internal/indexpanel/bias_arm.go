//go:build arm.6 && armprobe && arborprobe && biasprobe && !purego

package indexpanel

import "unsafe"

//go:noescape
func biasControlARM(dst *int32, src *byte, table, bias *uint32, m int)

//go:noescape
func biasEarlyARM(dst *int32, src *byte, table, bias *uint32, m int)

type Bias struct {
	*Arbor
	scan func(*int32, *byte, *uint32, *uint32, int)
}

// NewBias keeps the chosen scanner outside the packed left matrix.
// The two paths share even the indirect call and the right table.
func NewBias(p *Arbor, early bool) (*Bias, error) {
	if p == nil || p.mode != ArborCenter || p.k != 128 {
		return nil, ErrShape
	}
	scan := biasControlARM
	if early {
		scan = biasEarlyARM
	}
	return &Bias{p, scan}, nil
}

func (p *Bias) Mul4(dst []int32, b []int8, w []uint32) error {
	if p == nil || p.Arbor == nil || p.m < 1 || len(dst) != 4*p.m || len(b) != 512 || len(w) < p.WorkLen4() {
		return ErrShape
	}
	if uintptr(unsafe.Pointer(&w[0]))&7 != 0 || uintptr(unsafe.Pointer(&b[0]))&3 != 0 {
		return p.Arbor.Mul4(dst, b, w)
	}
	n := 2 * int(p.data[0]&127)
	base, bias := &w[0], &w[256+n]
	arborCenterARM(base, bias, &b[0], &p.data[1+n])
	if n > 0 {
		arborPairsARM(base, &w[256], &p.data[1], n/2)
	}
	p.scan(&dst[0], &p.data[1+n+16], base, bias, p.m)
	return nil
}
