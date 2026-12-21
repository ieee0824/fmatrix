package fmatrix

import (
	"math"
	"slices"
)

// A quick candidate for dense inputs. Work in exponents. Let L(x) be
// the smallest legal byte exponent (ignoring divisibility). Positive
// zero is unconstrained and its term is skipped below.
func scaleFloor(b uint32) int16 {
	e := int16(b>>23&255) - 133
	if b&0x807fffff == 0x80000000 {
		e--
	}
	return e
}

// Estimate t from B row maxima. Then take the smallest r and largest u
// satisfying all lower bounds for this t. The packer must still certify
// divisibility and every output scale. On failure use the general solver.
func predictAxes(a, b []float32, m, k, n int) []int16 {
	const inf int16 = 1024
	e := make([]int16, m+k+n)
	r, t, u := e[:m], e[m:m+k], e[m+k:]
	for j := range u {
		u[j] = inf
	}
	for l := range k {
		row := b[l*n : (l+1)*n]
		mx := -inf
		for _, x := range row {
			bits := math.Float32bits(x)
			if bits != 0 {
				mx = max(mx, scaleFloor(bits))
			}
		}
		if mx == -inf {
			continue
		}
		t[l] = mx
		for j, x := range row {
			bits := math.Float32bits(x)
			if bits != 0 {
				u[j] = min(u[j], mx-scaleFloor(bits))
			}
		}
	}
	for j := range u {
		if u[j] == inf {
			u[j] = 0
		}
	}
	for i := range m {
		mx := -inf
		for l, x := range a[i*k : (i+1)*k] {
			bits := math.Float32bits(x)
			if bits != 0 {
				mx = max(mx, scaleFloor(bits)+t[l])
			}
		}
		if mx != -inf {
			r[i] = mx
		}
	}
	if slices.Max(r)-slices.Min(u) > 100 || slices.Min(r)-slices.Max(u) < -126 {
		return nil
	}
	return e
}

// Certify and emit simultaneously. +0 has no exponent constraint.
// Sign changes are implemented as a two's-complement sign mask.
func checkedByte(x float32, h int16) (byte, bool) {
	b := math.Float32bits(x)
	if b == 0 {
		return 0, true
	}
	exp := int16(b >> 23 & 255)
	shift := uint(150 + h - exp)
	if exp == 0 || exp == 255 || shift < 16 || shift > 23 {
		return 0, false
	}
	mantissa := b&0x7fffff | 1<<23
	if mantissa<<(32-shift) != 0 {
		return 0, false
	}
	mask := int32(b) >> 31
	z := (int32(mantissa>>shift) ^ mask) - mask
	return byte(z), int32(int8(z)) == z
}

func (s *ScaledBytes) certify(a, b []float32, d int) bool {
	m, k, n := s.m, s.k, s.n
	r, t, u := s.e[:m], s.e[m:m+k], s.e[m+k:]
	for i := range m {
		for l, x := range a[i*k : (i+1)*k] {
			v, ok := checkedByte(x, r[i]-t[l])
			if !ok {
				return false
			}
			s.data[byteIndex(i, l, d)] = v
		}
	}
	base := ((m + 1) &^ 1) * d
	// Form B in 32-column strips to keep the scattered writes local.
	for j0 := 0; j0 < n; j0 += 32 {
		end := min(n, j0+32)
		for l := range k {
			for j, x := range b[l*n+j0 : l*n+end] {
				v, ok := checkedByte(x, t[l]-u[j0+j])
				if !ok {
					return false
				}
				s.data[base+byteIndex(j0+j, l, d)] = v
			}
		}
	}
	return true
}
