package main

// A section may use several calls with beta=1. Only at the section
// boundary do we check the low digits and recenter the observations.
const (
	rePart  = 1024
	reFixed = 512
	reWide  = 632
	reShift = 23
	reHalf  = 1 << (reShift - 1)
	reBias  = 64
	reInit  = 0x4040
	reBad   = 0x80
)

func reCount(k int) int {
	if k < 1 || k > prefixMax {
		panic("recenter depth")
	}
	return 1 + (k-1)/rePart
}

func reRule(support int, first, wide, mixed bool) prefixRule {
	half := reFixed
	if wide {
		previous := reWide
		if first {
			previous = 1
		}
		half = min(reWide, twistBase-previous-support)
	}
	return prefixRule{int32(half), mixed, false}
}

// One byte per observation. At most 31 recenters, each in [-2,2],
// keep both biased corrections in [2,126]. Even after an earlier
// rejection there is no carry across byte boundaries. The vector path
// updates two adjacent pairs by the same addition in a 32-bit word.
func reStep(raw twistCode, tag uint16, finite bool, v prefixRule) (twistCode, uint16) {
	if !finite {
		raw = twistCode{}
	}
	bad := !finite || !v.accepts(raw)
	a := (raw[0] + reHalf) >> reShift
	b := (raw[1] + reHalf) >> reShift
	tag = uint16(int32(tag) + a + (b << 8))
	if bad {
		tag |= reBad
	}
	return twistCode{raw[0] - (a << reShift), raw[1] - (b << reShift)}, tag
}

// At the last boundary we fold both bytes back into the two words
// of the observation. The tags can then be overwritten by the output.
func reFinal(z twistCode, tag uint16, finite bool, v prefixRule) prefixState {
	if !finite || tag&reBad != 0 || !v.accepts(z) {
		return prefixState{prefixBad, 0}
	}
	a, b := int32(tag&127)-reBias, int32(tag>>8)-reBias
	return prefixState{prefixOffset + z[0] + (a << reShift), z[1] + (b << reShift)}
}

// Direct recovery uses the compressed input throughout, including on
// a nonaligned left row. No full-depth buffer is needed on rejection.
func reRepair(table *roomRepair, left []byte, at, k int, right []byte, h, col int) (x [5]int) {
	for start := 0; start < k; start += 3072 {
		var sum int64
		for l := start; l < min(start+3072, k); l++ {
			index := at + l
			a := int64(tritTable[left[index/5]][index%5])
			sum += a * table.lookup[right[l*h+col]]
		}
		for d, y := range table.restore(sum) {
			x[d] += y
		}
	}
	return
}
