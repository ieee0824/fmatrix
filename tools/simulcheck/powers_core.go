package main

// Five 10-bit signed digits, one shared. The low order ambiguity
// of the first observation disappears modulo 2^10.
const powersLimit = 511

func encodePowers(x [5]int) (int, int) {
	return x[0] + 32*x[4] + 32768*x[1], x[4] + 32*x[2] + 32768*x[3]
}
func decodePowers(r, s int) [5]int {
	// Adding a known digit bias before extracting fields avoids
	// signed remainders. All intermediates fit signed int32.
	r += 512 * 32801
	s += 512 * 32801
	x := (r - 32*s) & 1023
	p := (r - x) >> 5
	w := p & 1023
	b := (s - w) >> 5
	return [5]int{x - 512, (p >> 10) - 512, (b & 1023) - 512, (b >> 10) - 512, w - 512}
}

func powersTable(scaled bool) *duetTable {
	t := new(duetTable)
	for i := range 243 {
		var x [5]int
		for j, f := range tritTable[i] {
			x[j] = int(f)
		}
		a, b := encodePowers(x)
		r, s := float32(a), float32(b)
		if scaled {
			r *= scaledUnit
			s *= scaledUnit
		}
		t.values[i] = [2]float32{r, s}
	}
	return t
}

var powersWeight = powerWeights()

func powerWeights() (w [256]int) {
	for i := range 243 {
		for _, x := range tritTable[i] {
			if x != 0 {
				w[i]++
			}
		}
	}
	return
}

// At K<=511 no examination of the data is required. Otherwise
// the left row with largest support bounds *all* right columns.
// With five trits per byte count concurrently with table expansion.
func readPowersLeft(dst []float32, src []byte, k int) bool {
	if k <= 0 || len(dst)%k != 0 || len(src) != (len(dst)+4)/5 {
		panic("powers left shape")
	}
	if k <= powersLimit {
		readPlain(dst, src)
		return true
	}
	high := 0
	if k%5 == 0 {
		for offset := 0; offset < len(dst); offset += k {
			n := 0
			row := dst[offset:][:k]
			for j, c := range src[offset/5:][:k/5] {
				n += powersWeight[c]
				x := &tritTable[c]
				p := row[j*5:][:5]
				p[0], p[1], p[2], p[3], p[4] = x[0], x[1], x[2], x[3], x[4]
			}
			high = max(high, n)
		}
	} else {
		readPlain(dst, src)
		for off := 0; off < len(dst); off += k {
			n := 0
			for _, x := range dst[off:][:k] {
				if x != 0 {
					n++
				}
			}
			high = max(high, n)
		}
	}
	return high <= powersLimit
}
