//go:build arm.6 && armprobe && walkprobe && !purego && !zeroprobe

package indexpanel

import "unsafe"

var tritWalkChecked bool

const walkPoison = 0x31c56f72

// Decode from an ordinal without using the update sequence in the assembly.
func walkDigit(id, j int) int32 {
	d := [9][2]int32{
		{0, 0}, {1, 0}, {1, -1}, {0, -1}, {-1, -1},
		{-1, 0}, {-1, 1}, {0, 1}, {1, 1},
	}
	hi, lo := id/9, id%9
	if j >= 2 {
		return d[hi][j-2]
	}
	if hi&1 != 0 {
		lo = 8 - lo
	}
	return d[lo][j]
}

func walkOrdinal(i, g int) int {
	switch i {
	case 0:
		if g&2 != 0 {
			return 80
		}
		return 0
	case 1:
		return 80
	case 2:
		return 40
	}
	return (i - 3 + 31*g) % 81
}

func walkCell(b *[512]int8, g, id, lane int) int32 {
	var sum int32
	for j := range 4 {
		sum += walkDigit(id, j) * int32(b[16*g+4*j+lane])
	}
	return sum
}

func checkWalkRun(groups, phase int) bool {
	const rows = 84
	var aw [8*rows + 4]uint32
	var bw [132]uint32
	var w [2*81*32 + 4]uint32
	var out [4*rows + 4]int32
	var expected [4 * rows]int32
	at, wp := 1+phase, 1
	if uintptr(unsafe.Pointer(&w[wp]))&7 != 0 {
		wp++
	}
	a := (*[32 * rows]byte)(unsafe.Pointer(&aw[at]))
	b := (*[512]int8)(unsafe.Pointer(&bw[at]))
	for j := range 128 {
		for lane := range 4 {
			b[4*j+lane] = int8((27+8*lane)*j + 43*lane - 128 + 53*phase)
		}
		if phase == 0 {
			b[4*j], b[4*j+1] = -128, 127
		}
	}
	for i := range rows {
		for g := range 32 {
			for lane := range 4 {
				expected[4*i+lane] += walkCell(b, g, walkOrdinal(i, g), lane)
			}
		}
	}
	for start := 0; start < 32; start += groups {
		n, cursor := min(groups, 32-start), 81
		for i := range rows {
			for j := range n {
				g := 2 * j
				if g >= n {
					g = 2*(n-j) - 1
				}
				slot := 81*g + walkOrdinal(i, start+g)
				delta := slot - cursor
				if j == 0 || j > n/2 {
					delta = -delta
				}
				if delta < 1 || delta > 242 {
					return false
				}
				a[32*i+start+j] = byte(delta)
				cursor = slot
			}
		}
	}
	savedA, savedB := aw, bw
	for _, m := range [...]int{1, 2, 3, 17, rows} {
		for i := range w {
			w[i] = walkPoison
		}
		for i := range out {
			out[i] = walkPoison
		}
		tritWalkARM(&out[at], &a[0], &b[0], &w[wp], m, groups)
		if aw != savedA || bw != savedB {
			return false
		}
		for i, v := range out {
			want := int32(walkPoison)
			if i >= at && i < at+4*m {
				want = expected[i-at]
			}
			if v != want {
				return false
			}
		}
		// The last two tables overwrite only the first two physical
		// groups of the preceding pass. Check all surviving entries.
		for i, val := range w {
			if i < wp || i >= wp+2*81*groups {
				if val != walkPoison {
					return false
				}
				continue
			}
			g, id := (i-wp)/162, ((i-wp)/2)%81
			if groups != 32 {
				if g < 2 {
					g += 30
				} else {
					g += 30 - groups
				}
			}
			lane := (i - wp) & 1
			lo := uint32(uint16(walkCell(b, g, id, lane)))
			hi := uint32(uint16(walkCell(b, g, id, lane+2)))
			if val != lo|hi<<16 {
				return false
			}
		}
	}
	return true
}

// CheckTritWalkARM covers both word alignments, all 81 coefficients per
// group, the two-group tails and the maximum +/-16384 final lane values.
func CheckTritWalkARM() bool {
	if !tritWalkChecked {
		for _, n := range [...]int{32, 6, 3} {
			if !checkWalkRun(n, 0) || !checkWalkRun(n, 1) {
				return false
			}
		}
		tritWalkChecked = true
	}
	return true
}
