//go:build arm.6 && !purego && (!armprobe || mirrorprobe)

package indexpanel

//go:noescape
func mirrorARM(dst *int32, b *int8, w *uint32, tape *uint32, words, deltas int, extra *[4]int32)

func (p *MirrorPlan) nativeMirror(dst []int32, b []int8, w []uint32, extra *[4]int32) bool {
	var table *uint32
	if len(w) > 0 {
		table = &w[0]
	}
	mirrorARM(&dst[0], &b[0], table, &p.tape[0], len(p.tape), len(w)/4, extra)
	return true
}
