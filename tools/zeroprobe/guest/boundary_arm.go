//go:build arm.6 && armprobe && zeroprobe && boundaryprobe

package main

import "fmatrix/internal/method4"

// Distance between output planes, measured in int32 elements. All four
// planes start at the same L1 set. Multiplication kernels only see one.
const plane = 65536

// Both groups run this same loop. No method-specific branch per product.
//
//go:noinline
func repeatBoundary(all []int32, b []int8, w []uint32, size, stride, reps int) bool {
	for j := 0; j < reps; j++ {
		i := (j & 3) * stride
		if current.Mul4(all[i:i+size:i+size], b, w) != nil {
			return false
		}
	}
	return true
}

func runBoundary(box []uint32, cursor *uint32, b []int8, scratch []uint32, want []int32) {
	count, n := len(want), len(scratch)-1
	w := scratch[:n:n]
	all := region[int32](dest, 4*plane)
	turn := int(box[4]) >= method4.BoundaryTurn
	switch box[0] {
	case 2:
		for i := range scratch {
			scratch[i] = guard
		}
		for j := range 4 {
			pos := j * plane
			all[pos+count] = guard
			for i, v := range want {
				all[pos+i] = ^v
			}
		}
		if current.Mul4(all[:count:count], b, w) != nil {
			box[6] = 5
			return
		}
	case 3:
		stride := 0
		if turn {
			stride = plane
		}
		if !repeatBoundary(all, b, w, count, stride, int(box[5])) {
			box[6] = 6
			return
		}
		box[6] = 0
		return
	case 4:
	default:
		return
	}
	if scratch[n] != guard || *cursor != arena+box[9] {
		box[6] = 7
		return
	}
	for j := range 4 {
		pos := j * plane
		if all[pos+count] != guard {
			box[6] = 7
			return
		}
		used := j == 0 || (turn && box[0] == 4)
		for i, v := range want {
			expected := v
			if !used {
				expected = ^v
			}
			if all[pos+i] != expected {
				box[6] = 8
				box[10] = uint32(pos + i + 1)
				return
			}
			if box[0] == 2 && j == 0 {
				all[i] = ^v
			}
		}
	}
	box[6] = 0
}
