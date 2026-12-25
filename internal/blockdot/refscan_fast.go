//go:build !purego && ((armprobe && arm && arm.6) || (chainbench && arm64))

package blockdot

//go:noescape
func restoreScans4(dst, partial *int32, code *uint16, spans *uint32, n int)

func (p *ScanRefs4) Mul4(dst []int32, b []int8, w []uint32) error {
	return p.multiply(dst, b, w, true)
}

// MulGo4 holds the representation and partial product kernel fixed.
func (p *ScanRefs4) MulGo4(dst []int32, b []int8, w []uint32) error {
	return p.multiply(dst, b, w, false)
}

func (p *ScanRefs4) multiply(dst []int32, b []int8, w []uint32, fast bool) error {
	if p == nil || p.left.parts == nil || len(dst) != 4*p.left.m || len(b) != 4*p.left.k || len(w) < p.WorkLen4() {
		return ErrShape
	}
	if p.left.Classes() == 0 {
		clear(dst)
		return nil
	}
	table, tmp := p.left.split(w[:p.WorkLen4()])
	if err := p.left.parts.Mul4(tmp, b, table); err != nil {
		return err
	}
	if fast {
		restoreScans4(&dst[0], &tmp[0], &p.code[0], &p.spans[0], len(p.spans))
	} else {
		p.restore(dst, tmp)
	}
	return nil
}
