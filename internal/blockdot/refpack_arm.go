//go:build arm.6 && armprobe && !purego

package blockdot

func (p *RefPack4) Run(b []int8, w []uint32, dst []int32, fresh bool) bool {
	if p == nil || p.left.parts == nil || len(dst) != 4*p.left.m || len(b) != 4*p.left.k || len(w) != p.WorkLen4() {
		return false
	}
	if p.Classes() == 0 {
		clear(dst)
		return true
	}
	table, tmp := p.left.split(w)
	if !p.left.parts.Run(b, table, tmp, fresh) {
		return false
	}
	p.restore(dst, tmp)
	return true
}

func (p *RefPack4) OctetCounts() (int, int, int, int) { return p.left.parts.OctetCounts() }
