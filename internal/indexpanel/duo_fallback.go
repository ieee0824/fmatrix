//go:build !armprobe || (cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && corpus128probe && widekeysprobe && suffixesprobe && peelprobe && gridprobe && duoprobe && (purego || !arm.6))

package indexpanel

func (p *DuoPlan) duoProduct(dst []int32, b []int8, w []uint32) error {
	return p.cuts.Mul4(dst, b, w)
}
