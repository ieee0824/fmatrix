package main

// m observations recover 2m+1 digits. First m coordinates are
// separate low digits, last m+1 form a chain of overlapping pairs.
// Use g^m=q so the endpoint and low digits share one threshold.
type ladderRule struct{ m, g, q int }

func newLadder(m, g int) ladderRule {
	if g%2 != 0 || m < 2 || m > 3 || m == 2 && (g < 32 || g > 64) || m == 3 && (g < 12 || g > 18) {
		panic("unsupported ladder width")
	}
	q := g * g
	if m == 3 {
		q *= g
	}
	return ladderRule{m, g, q}
}

// Fixed choices, independent of the data. A loose variant uses
// the full depth without reading even the left row weights.
func ladderChoice(k, m int, loose bool) ladderRule {
	if k < 1 || k > 5120 {
		panic("ladder depth")
	}
	if m == 3 {
		switch {
		case k <= 1536:
			return newLadder(m, 12)
		case k <= 3072:
			return newLadder(m, 14)
		case k <= 4608:
			return newLadder(m, 16)
		default:
			return newLadder(m, 18)
		}
	}
	if loose {
		switch {
		case k <= 1536:
			return newLadder(m, 42)
		case k <= 2048:
			return newLadder(m, 48)
		case k <= 2560:
			return newLadder(m, 54)
		default:
			return newLadder(m, 56)
		}
	}
	switch {
	case k <= 1536:
		return newLadder(m, 36)
	case k <= 2048:
		return newLadder(m, 42)
	case k <= 2560:
		return newLadder(m, 46)
	case k <= 3072:
		return newLadder(m, 48)
	case k <= 3584:
		return newLadder(m, 52)
	case k <= 4096:
		return newLadder(m, 56)
	default:
		return newLadder(m, 60)
	}
}

func (v ladderRule) encode(x [7]int) (z [3]int) {
	for i := range v.m {
		z[i] = x[i] + v.q*(x[v.m+i]+v.g*x[v.m+i+1])
	}
	return
}

// Missing observations are indexed by a bit mask. Each breaks
// the chain in two. Recover only the missing low coordinate and
// one endpoint for each resulting component. A finite but uncertain
// coordinate is recomputed on its own.
func (v ladderRule) recover(z [3]int, missing, bound int, direct func(int) int) (x [7]int) {
	m, g, q := v.m, v.g, v.q
	var top [3]int
	for i := range m {
		if missing&(1<<i) != 0 {
			x[i] = direct(i)
			continue
		}
		low := centeredOdd(z[i], q)
		if oddAbs(low)+bound >= q {
			low = direct(i)
		}
		x[i] = low
		top[i] = (z[i] - low) / q
	}
	if missing != 0 {
		x[m] = direct(m)
	} else {
		t := 0
		for i := m - 1; i >= 0; i-- {
			t = top[i] - g*t
		}
		x[m] = centeredOdd(t, q)
		if oddAbs(x[m])+bound >= q {
			x[m] = direct(m)
		}
	}
	for i := range m {
		if missing&(1<<i) != 0 {
			x[m+i+1] = direct(m + i + 1)
		} else {
			x[m+i+1] = (top[i] - x[m+i]) / g
		}
	}
	return
}

var ladderTrits = func() (table [2187][7]int8) {
	for i := range table {
		t := i
		for j := range 7 {
			table[i][j] = int8(t%3) - 1
			t /= 3
		}
	}
	return
}()

type ladderCodes struct {
	bytes []byte
	words []uint16
}

func (c ladderCodes) index(pos int) int {
	if c.bytes != nil {
		return int(c.bytes[pos])
	}
	return int(c.words[pos])
}
func (c ladderCodes) size() int { return len(c.bytes) + 2*len(c.words) }

func (v ladderRule) pack(right []int8, k, h int) (ladderCodes, []float32) {
	n := (2*v.m + 1) * h
	if len(right) != k*n {
		panic("ladder shape")
	}
	var c ladderCodes
	if v.m == 2 {
		c.bytes = make([]byte, k*h)
	} else {
		c.words = make([]uint16, k*h)
	}
	packed := make([]float32, v.m*h*k)
	for row := range k {
		for col := range h {
			code := 0
			var x [7]int
			for j := 2 * v.m; j >= 0; j-- {
				x[j] = int(right[row*n+j*h+col])
				code = code*3 + x[j] + 1
			}
			if v.m == 2 {
				c.bytes[row*h+col] = byte(code)
			} else {
				c.words[row*h+col] = uint16(code)
			}
			z := v.encode(x)
			for j := range v.m {
				packed[(v.m*row+j)*h+col] = scaledUnit * float32(z[j])
			}
		}
	}
	return c, packed
}
