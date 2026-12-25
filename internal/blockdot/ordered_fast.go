//go:build !purego && ((armprobe && arm && arm.6) || (chainbench && arm64))

package blockdot

//go:noescape
func restoreOrdered4(dst, partial *int32, code *uint16, desc *uint32, n int)

// Restore4 measures P alone, with the same completed TB table for each plan.
func (p *OrderedRefs4) Restore4(dst, partial []int32) error {
	if p == nil || p.left.parts == nil || len(dst) != 4*p.left.m || len(partial) != 4*p.left.Classes() {
		return ErrShape
	}
	if len(p.desc) == 0 {
		clear(dst)
		return nil
	}
	restoreOrdered4(&dst[0], &partial[0], &p.data[0], &p.desc[0], len(p.desc))
	return nil
}
func (p *ScanRefs4) Restore4(dst, partial []int32) error {
	if p == nil || p.left.parts == nil || len(dst) != 4*p.left.m || len(partial) != 4*p.left.Classes() {
		return ErrShape
	}
	if len(p.spans) == 0 {
		clear(dst)
		return nil
	}
	restoreScans4(&dst[0], &partial[0], &p.code[0], &p.spans[0], len(p.spans))
	return nil
}
func (q *Factors4) Restore4(dst, partial []int32) error {
	if q == nil || q.parts == nil || len(dst) != 4*q.m || len(partial) != 4*q.Classes() {
		return ErrShape
	}
	if q.Classes() == 0 {
		clear(dst)
		return nil
	}
	q.restoreFast(dst, partial)
	return nil
}

// Partial4 forms the TB table and returns a view into the supplied workspace.
func (q *Factors4) Partial4(b []int8, w []uint32) ([]int32, error) {
	if q == nil || q.parts == nil || len(b) != 4*q.k || len(w) < q.WorkLen4() {
		return nil, ErrShape
	}
	if q.Classes() == 0 {
		return nil, nil
	}
	table, tmp := q.split(w[:q.WorkLen4()])
	if err := q.parts.Mul4(tmp, b, table); err != nil {
		return nil, err
	}
	return tmp, nil
}

func (p *OrderedRefs4) Mul4(dst []int32, b []int8, w []uint32) error {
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
	restoreOrdered4(&dst[0], &tmp[0], &p.data[0], &p.desc[0], len(p.desc))
	return nil
}
