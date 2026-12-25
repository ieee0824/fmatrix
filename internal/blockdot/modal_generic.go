//go:build chainbench || armprobe

package blockdot

func (p *Modal4) Mul4(dst []int32, b []int8, w []uint32) error {
	return p.MulGo4(dst, b, w)
}
