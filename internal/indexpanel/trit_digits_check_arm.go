//go:build arm.6 && armprobe && digit3probe && tritprobe && code16probe && statesprobe && !purego && !zeroprobe

package indexpanel

import "unsafe"

var checkedTritDigits bool

func checkTritDigitCase(phase int) bool {
	const n = 31
	const poison = 0x5b76a51d
	var a [128 * n]int8
	var bw [132]uint32
	var aw [8*n + 4]uint32
	var work [868]uint32
	var out [4*n + 4]int32
	var expected [4 * n]int32
	start := 1 + phase
	b := (*[512]int8)(unsafe.Pointer(&bw[start]))
	for j := range b {
		b[j] = int8((j+73*phase)*37 - 128)
		if phase == 0 {
			if j%4 == 0 {
				b[j] = -128
			}
			if j%4 == 1 {
				b[j] = 127
			}
		}
	}
	for i := range n {
		for j := range 128 {
			g, pos := 0, j
			if j >= 2 {
				g, pos = 1+(j-2)/3, (j-2)%3
			}
			v := (i + 24 + 17*g) % 27
			for range pos {
				v /= 3
			}
			x := int8(v%3) - 1
			if i < 3 {
				x = [3]int8{1, -1, 0}[i]
			}
			a[128*i+j] = x
			for lane := range 4 {
				expected[4*i+lane] += int32(x) * int32(b[4*j+lane])
			}
		}
	}
	wi, oi := 1, 1
	if uintptr(unsafe.Pointer(&work[wi]))&7 != 0 {
		wi++
	}
	if uintptr(unsafe.Pointer(&out[oi]))&7 != 0 {
		oi++
	}
	savedB := bw
	for _, spec := range tritDigitLayouts {
		for _, m := range [...]int{1, 2, 3, 17, n - 1, n} {
			p, err := PackTritDigits(a[:m*128], m, 128, spec.small, spec.delta)
			if err != nil {
				return false
			}
			bytes := (*[32 * n]byte)(unsafe.Pointer(&aw[start]))[:p.Bytes()]
			copy(bytes, p.data)
			p.data = bytes
			savedA := aw
			for i := range work {
				work[i] = poison
			}
			for i := range out {
				out[i] = poison
			}
			if !p.nativeDigits(out[oi:oi+4*m], b[:], work[wi:wi+p.WorkLen4()]) ||
				aw != savedA || bw != savedB {
				return false
			}
			for j, v := range work {
				if (j < wi || j >= wi+p.WorkLen4()) && v != poison {
					return false
				}
			}
			for j, v := range out {
				want := int32(poison)
				if j >= oi && j < oi+4*m {
					want = expected[j-oi]
				}
				if v != want {
					return false
				}
			}
		}
	}
	return true
}

// CheckTritDigitsARM verifies the native entry points, including the
// 4-byte and 8-byte source alignments, before a probe uses them.
func CheckTritDigitsARM() bool {
	if !checkedTritDigits {
		checkedTritDigits = checkTritDigitCase(0) && checkTritDigitCase(1)
	}
	return checkedTritDigits
}
