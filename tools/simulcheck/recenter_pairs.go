package main

// The two-column control needs only one running float. A section
// changes x+4096*y by at most d*4097. Check its incoming magnitude
// before the next addition, so any reduction order is exact. A large
// finite marker survives every later section by nearest rounding.
const (
	rePairDepth         = 2048
	reMarker    float32 = 0x1p64
)

func rePairLimit(next int) int { return 1<<24 - 1 - 4097*next }
func rePairCheck(raw float32, next int) (x, y int, ok bool) {
	cap := float32(rePairLimit(next))
	if !(raw >= -cap && raw <= cap) {
		return 0, 0, false
	}
	z := int(raw)
	q := (z + 1024) >> 12
	low := z - (q << 12)
	return low, q, low < 1024
}

// One pair is split across each two adjacent five-trit bytes.
func rePairRepair(left []byte, at, k int, right []byte, h, col int) (x, y int) {
	for l := range k {
		i := at + l
		a := int(tritTable[left[i/5]][i%5])
		off := 2 * ((l*h + col) / 5)
		r := col % 5
		if r == 2 {
			x += a * int(tritTable[right[off]][4])
			y += a * int(tritTable[right[off+1]][4])
		} else {
			if r > 2 {
				r -= 3
				off++
			}
			t := &tritTable[right[off]]
			x += a * int(t[r])
			y += a * int(t[r+2])
		}
	}
	return
}
