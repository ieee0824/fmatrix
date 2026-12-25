//go:build chainbench && !purego

package blockdot

func (p *RefPack4) Mul4(dst []int32, b []int8, w []uint32) error {
	if p == nil || p.left.parts == nil || len(dst) != 4*p.left.m || len(b) != 4*p.left.k || len(w) < p.WorkLen4() {
		return ErrShape
	}
	if p.Classes() == 0 {
		clear(dst)
		return nil
	}
	table, tmp := p.left.split(w)
	if err := p.left.parts.Mul4(tmp, b, table); err != nil {
		return err
	}
	p.restore(dst, tmp)
	return nil
}
