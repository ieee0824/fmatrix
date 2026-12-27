//go:build !purego && !armprobe

package indexpanel

//go:noescape
func overlayARM64(dst *int32, b *int8, w *uint32, low, starts *uint16, high, stack *uint32, nl, blocks, p, a int)

func (p *OverlayPlan) nativeOverlay(dst []int32, b []int8, w []uint32) bool {
	overlayARM64(&dst[0], &b[0], &w[0], &p.low[0], &p.starts[0], &p.high[0], &w[2*p.slots], len(p.low), p.blocks, p.p, p.a)
	return true
}
