//go:build purego || (!arm64 && !arm.6)

package blockdot

func (a *Cell4) ordered(dst []int32, b []int8, w []uint32) error {
	a.order.right16(b, w, 0)
	return a.p.Mul4(dst, w)
}
