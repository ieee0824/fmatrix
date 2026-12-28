//go:build arm.6 && armprobe && positionprobe && pairs512probe && arborprobe && !purego && !zeroprobe

package indexpanel

import "unsafe"

var ahead512Checked bool

// CheckAhead512ARM exercises both back edges. In the long cases every
// positive width is preceded by an empty row. The final row can be
// empty even when the low and high cursors met on a single header byte.
func CheckAhead512ARM() bool {
	if ahead512Checked {
		return true
	}
	const guard = 0x14725836
	var widths [257]byte
	for t := 1; t <= 128; t++ {
		widths[2*t-1] = byte(t)
	}
	storage := make([]uint32, 1028)
	at := 1
	if uintptr(unsafe.Pointer(&storage[at]))&7 != 0 {
		at++
	}
	tab := storage[at : at+1024]
	storage[at-1], storage[at+1024] = guard, guard
	for j := range tab {
		tab[j] = 0xf2318a77*uint32(j) + 0x74ba15cd
	}
	tab[0], tab[1] = 0x7fff8000, 0xffff0001
	const maxBytes = 2*(128*129/2) + len(widths)
	stream := make([]byte, maxBytes+16)
	start := 4 + int(-uintptr(unsafe.Pointer(&stream[0]))&3)
	output := make([]int32, 4*len(widths)+2)
	for _, skew := range [...]int{0, 2} {
		off := start + skew
		src := stream[off:]
		if uintptr(unsafe.Pointer(&src[0]))&3 != uintptr(skew) {
			return false
		}
		for _, rows := range [][]byte{{0}, {1}, {1, 0}, {0, 1, 0, 0}, widths[:256], widths[:]} {
			t := 0
			for _, w := range rows {
				t += int(w)
			}
			size := 2*t + len(rows)
			for j := range t {
				delta := 8 * (1 + j%511)
				src[2*j], src[2*j+1] = byte(delta), byte(delta>>8)
			}
			for i, w := range rows {
				src[size-1-i] = w
			}
			got := output[:4*len(rows)+2]
			for j := range got {
				got[j] = guard
			}
			stream[off-1], src[size] = 0xa5, 0x5a
			pairsAhead512ARM(&got[1], &src[0], &tab[0], size)
			if got[0] != guard || got[len(got)-1] != guard ||
				stream[off-1] != 0xa5 || src[size] != 0x5a ||
				storage[at-1] != guard || storage[at+1024] != guard {
				return false
			}
			// Compute each lane independently from the known ID sequence.
			// Narrow only once to test that a carry cannot leak across lanes.
			k := 0
			for i, w := range rows {
				for lane := range 4 {
					shift := 16 * (lane & 1)
					v := int32(int16(tab[lane/2] >> shift))
					for j := range int(w) {
						id := 1 + (k+j)%511
						v += int32(int16(tab[2*id+lane/2] >> shift))
					}
					if got[1+4*i+lane] != int32(int16(v)) {
						return false
					}
				}
				k += int(w)
			}
		}
		for j := range 6 {
			output[j] = guard
		}
		for t := 129; t <= 255; t++ {
			src[0] = byte(t)
			pairsAhead512ARM(&output[1], &src[0], &tab[0], 1)
			for _, v := range output[:6] {
				if v != guard {
					return false
				}
			}
		}
	}
	ahead512Checked = true
	return true
}
