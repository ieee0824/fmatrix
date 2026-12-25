//go:build (chainbench || armprobe) && (purego || !((arm64 && chainbench) || (arm && arm.6 && armprobe)))

package blockdot

func (p *FlexSpan4) Mul4(dst []int32, b []int8, w []uint32) error {
	return p.MulGo4(dst, b, w)
}
