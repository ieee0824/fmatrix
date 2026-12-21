//go:build !purego

package fmatrix

import "golang.org/x/sys/cpu"

// SDOT is optional on ARM64. The same interleaved bytes serve the
// portable, ARMv6 DSP and ARM64 implementations without repacking.
func (s *ScaledBytes) byteTiles(c []float32, d, base int) (int, int) {
	if !cpu.ARM64.HasASIMDDP || s.m < 8 || s.n < 8 {
		return 0, 0
	}
	rows, cols := s.m&^7, s.n&^7
	for i := 0; i < rows; i += 8 {
		for j := 0; j < cols; j += 8 {
			byteTile(&c[i*s.n+j], &s.data[i*d], &s.data[base+j*d], &s.e[i], &s.e[s.m+s.k+j], d, s.n*4)
		}
	}
	return rows, cols
}
