//go:build !purego

package lowbit

//go:noescape
func segmentDot(dst *float32, data, x *int8, explicit *uint8, scales *float32, strips, blocks int)

func (p *SegmentedLeft) nativeSegments(dst []float32, x []int8, explicit []uint8) bool {
	if !HasDot() || p.m%8 != 0 || p.k%16 != 0 {
		return false
	}
	var u *uint8
	if explicit != nil {
		u = &explicit[0]
	}
	segmentDot(&dst[0], &p.data[0], &x[0], u, &p.scale[0], p.m/8, p.k/16)
	return true
}
