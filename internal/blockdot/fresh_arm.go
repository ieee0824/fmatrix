//go:build arm.6 && armprobe && !purego

package blockdot

// Fresh-right adapters for cross-architecture comparisons.
func (q *Octets4) Mul4(dst []int32, b []int8, w []uint32) error {
	if q.p.stride == 0 && len(dst) == 4*q.p.m && len(b) == 4*q.p.k {
		clear(dst)
		return nil
	}
	if !q.Run(b, w, dst, true) {
		return ErrShape
	}
	return nil
}
func (q *Factors4) Mul4(dst []int32, b []int8, w []uint32) error {
	if !q.Run(b, w, dst, true) {
		return ErrShape
	}
	return nil
}
func (q *Factors4) MulFast4(dst []int32, b []int8, w []uint32) error {
	if !q.RunWithGather(b, w, dst, true, true) {
		return ErrShape
	}
	return nil
}
func (q *PartialDict4) Mul4(dst []int32, b []int8, w []uint32) error {
	if !q.Run(b, w, dst, true) {
		return ErrShape
	}
	return nil
}
func (q *RefPack4) Mul4(dst []int32, b []int8, w []uint32) error {
	if !q.Run(b, w, dst, true) {
		return ErrShape
	}
	return nil
}
