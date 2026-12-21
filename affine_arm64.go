//go:build !purego

package fmatrix

import (
	"golang.org/x/sys/cpu"
	"math"
)

func (p *AffineBytes) affineTiles(c []float32, d, base int) (int, int) {
	if !cpu.ARM64.HasASIMDDP || p.m < 8 || p.n < 8 {
		return 0, 0
	}
	rows, cols := p.m&^7, p.n&^7
	// With nil scales byteTile stores the raw int32 lanes. No FP arithmetic
	// is performed on these bits before the affine correction.
	var raw [64]float32
	for i := 0; i < rows; i += 8 {
		for j := 0; j < cols; j += 8 {
			byteTile(&raw[0], &p.data[i*d], &p.data[base+j*d], nil, nil, d, 32)
			for r := range 8 {
				for q := range 8 {
					dot := int32(math.Float32bits(raw[r*8+q]))
					c[(i+r)*p.n+j+q] = affineValue(p.axis[i+r], p.axis[p.m+j+q], dot)
				}
			}
		}
	}
	return rows, cols
}
