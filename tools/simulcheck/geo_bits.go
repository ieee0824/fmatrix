package main

import "math/bits"

// Interleaved nonzero and negative masks. A probe gives the exact
// signed dot, even on inputs for which the packed sum was rounded.
type geoMask struct{ nonzero, negative uint64 }

func geoMaskLine(dst []geoMask, x []int8, k, stride int) {
	for i := range dst {
		var m geoMask
		for j := 64 * i; j < min(k, 64*i+64); j++ {
			v := int(x[j*stride])
			m.nonzero |= uint64(v&1) << (j & 63)
			m.negative |= uint64((v>>1)&1) << (j & 63)
		}
		dst[i] = m
	}
}

func geoDot(a, b []geoMask) int {
	v := 0
	for i, x := range a {
		z := x.nonzero & b[i].nonzero
		v += bits.OnesCount64(z) - 2*bits.OnesCount64(z&(x.negative^b[i].negative))
	}
	return v
}
