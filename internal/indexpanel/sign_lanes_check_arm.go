//go:build arm.6 && armprobe && lanesprobe && seamsprobe && passesprobe && signsprobe && tritprobe && code16probe && statesprobe && !purego && !zeroprobe

package indexpanel

import "unsafe"

// Check the assembly without letting the unaligned fallback substitute.
// Compare direct bit-by-bit packing in the established implementations.
// A signed or unsigned neighbor at either end must stay intact.
func checkLaneKernel(m, phase int) bool {
	const rows = 132
	var aw [32*rows + 4]uint32
	var dst [4*rows + 4]uint32
	start := 1 + phase
	raw := (*[128 * rows]int8)(unsafe.Pointer(&aw[start]))
	a := raw[:m*128]
	for i := range a {
		a[i] = -1
		r := i / 128
		if r == 0 || (r < 129 && r-1 == i%128) || (r >= 129 && (i*197>>3)&1 != 0) {
			a[i] = 1
		}
	}
	before := aw
	for layout := 0; layout < 3; layout++ {
		var want []byte
		switch layout {
		case lanesRows:
			p, err := PackTritSigns(a, m, 128, 1)
			if err != nil {
				return false
			}
			want = p.data
		case lanesPairs:
			p, err := PackSignPasses(a, m, 128, 1)
			if err != nil {
				return false
			}
			want = p.data
		case lanesQuads:
			p, err := PackSignSeams(a, m, 128, seamShared4)
			if err != nil {
				return false
			}
			want = p.data
		}
		for i := range dst {
			dst[i] = signsGuard
		}
		data := (*[16 * rows]byte)(unsafe.Pointer(&dst[start]))
		if signLanesARM(&data[0], &a[0], m, layout) != 0 || before != aw {
			return false
		}
		for i, v := range want {
			if data[i] != v {
				return false
			}
		}
		if m == 1 && phase == 0 {
			// Exercise every invalid byte on each lane, including input
			// outside the sign mask that gets shifted out of the word.
			for lane := range 4 {
				for b := range 256 {
					at := (b*4 + lane) % 128
					save := a[at]
					a[at] = int8(b)
					ok := signLanesARM(&data[0], &a[0], m, layout) == 0
					a[at] = save
					if ok != (b == 1 || b == 255) {
						return false
					}
				}
			}
		}
		for i, v := range dst {
			if (i < start || i >= start+4*m) && v != signsGuard {
				return false
			}
		}
		if before != aw {
			return false
		}
	}
	return true
}

func CheckSignLanesARM() bool {
	for phase := range 2 {
		for _, m := range [...]int{1, 2, 3, 5, 8, 132} {
			if !checkLaneKernel(m, phase) {
				return false
			}
		}
	}
	return true
}
