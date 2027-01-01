package main

// One linear check is shared by g right triples. A zero difference
// forces every admissible carry to vanish, not merely their vector sum.
type bandRule struct {
	b, c, p, q, g, skip int
	low, mid            [16]int
}

func bandChoice(k int) (v bandRule) {
	switch {
	case k <= 512:
		v.b, v.c, v.p, v.q, v.g, v.skip = 393, 197, 1, 2, 16, 16
		for i := range v.g {
			v.mid[i] = 1 << i
		}
	case k <= 768:
		v.b, v.c, v.p, v.q, v.g, v.skip = 281, 191, 2, 3, 8, 0
		v.low[0] = -15176
		v.mid = [16]int{1, 9, 27, 83, 282, 814, 2458, 7395}
	case k <= 1024:
		v.b, v.c, v.p, v.q, v.g, v.skip = 201, 201, 4, 4, 6, 3
		v.suffix(67, 1428)
	case k <= 1152:
		v.b, v.c, v.p, v.q, v.g, v.skip = 187, 187, 5, 5, 5, 3
		v.suffix(187, 4612)
	default:
		panic("band shape")
	}
	return
}

func (v *bandRule) suffix(d, u int) {
	power := 1
	for i := range v.skip {
		v.mid[i] = power
		power *= v.p
	}
	power = 1
	for i := v.skip; i < v.g; i++ {
		v.low[i], v.mid[i] = -u*power, d*power
		power *= v.p
	}
}

func (v bandRule) checkBound() int {
	bound := 0
	for i := range v.g {
		bound += oddAbs(v.low[i])*(v.b/2+4) + oddAbs(v.mid[i])*(v.c/2+4)
	}
	return bound
}

func (v bandRule) limits(mass, w0, w1 int) peakLimit {
	return peakLimit{min((1<<24)-512, (1<<25)-mass), v.p*v.b - w0 - 1, v.q*v.c - v.p - w1}
}

// A single bound for the top quotient and both residuals.
// Negative thresholds deliberately mark every position for inspection.
func (v bandRule) guard(l peakLimit) int {
	if l.raw < 0 {
		return -1
	}
	return min(l.raw/(1+v.b+v.b*v.c), l.low, l.mid, ((1<<24)-512)/(v.b*v.c)-1)
}
