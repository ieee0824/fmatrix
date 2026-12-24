package worddot

// PackLevels augments each panel budget with at most 15 bytes. Per
// threshold h and sign the byte records the largest number of entries
// of that sign and magnitude >= h in any one row, capped at floor(q/2).
func PackLevels(a []int8, m, k, w, q int) (*Planes, error) {
	return packCentered(a, m, k, w, q, thresholds)
}

// allowance lives only while planning. The retained arrays store the
// limits for all panels and the threshold counts separately.
type allowance struct {
	budget
	levels []byte
}

func (l *Planes) rule(panel int) allowance {
	a := allowance{budget: l.limits[panel]}
	if l.levels != nil {
		width := (1 << l.w) - 1
		a.levels = l.levels[panel*width : (panel+1)*width]
	}
	return a
}

// Summing the threshold counts before clipping recovers both signed
// masses, because each weight contributes once per unit of magnitude.
func recordLevels(dst []byte, src []int8, w int) (uint16, uint16) {
	var hist [16]uint16
	u := 1 << (w - 1)
	for _, v := range src {
		hist[u+int(v)]++
	}
	var pos, neg, plus, minus int
	d := len(src) / 2
	for h := u; h >= 1; h-- {
		if h < u {
			pos += int(hist[u+h])
			plus += pos
			dst[h-1] = max(dst[h-1], byte(min(d, pos)))
		}
		neg += int(hist[u-h])
		minus += neg
		dst[u-1+h-1] = max(dst[u-1+h-1], byte(min(d, neg)))
	}
	return uint16(plus), uint16(minus)
}

// Sum the allowed coefficient heights over ranks [start,start+count).
// The stored numbers are nonincreasing, one per unit of height.
func capacity(levels []byte, start, count uint32) uint32 {
	var units uint32
	for _, v := range levels {
		if uint32(v) <= start {
			break
		}
		units += min(uint32(v)-start, count)
	}
	return units
}
