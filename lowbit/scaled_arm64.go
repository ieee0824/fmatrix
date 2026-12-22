//go:build !purego

package lowbit

//go:noescape
func group4(dst *float32, data, x *int8, sums *int32, scales *float32, strips, groups, blocks, last int)

//go:noescape
func groupBalanced(dst *float32, data, x *int8, sums *int32, scales *float32, strips, groups, blocks, last int)

//go:noescape
func groupQuad(dst *float32, data, x *int8, sums *int32, scales *float32, strips, groups, blocks, last int)

//go:noescape
func groupQuadBalanced(dst *float32, data, x *int8, sums *int32, scales *float32, strips, groups, blocks, last int)

//go:noescape
func group8(dst *float32, data, x *int8, sums *int32, scales *float32, strips, groups, blocks, last int)

func (s *ScaledLeft) nativeScaled(dst []float32, data, x []int8, sums []int32, scales []float32) int {
	if !HasDot() || len(dst) < 8 || len(x)%16 != 0 || s.group%16 != 0 {
		return 0
	}
	rows := len(dst) &^ 7
	last := (len(x) - (s.groups-1)*s.group) / 16
	switch s.layout.width {
	case 4:
		if s.quad {
			if s.balanced {
				groupQuadBalanced(&dst[0], &data[0], &x[0], nil, &scales[0], rows/8, s.groups, s.group/16, last)
			} else {
				groupQuad(&dst[0], &data[0], &x[0], &sums[0], &scales[0], rows/8, s.groups, s.group/16, last)
			}
			return rows
		}
		if s.balanced {
			groupBalanced(&dst[0], &data[0], &x[0], nil, &scales[0], rows/8, s.groups, s.group/16, last)
			return rows
		}
		group4(&dst[0], &data[0], &x[0], &sums[0], &scales[0], rows/8, s.groups, s.group/16, last)
	case 8:
		group8(&dst[0], &data[0], &x[0], nil, &scales[0], rows/8, s.groups, s.group/16, last)
	default:
		return 0
	}
	return rows
}
