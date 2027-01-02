package main

// A group is certified either by six units of carry distance or by
// ruling out a single carry of magnitude two (the binary control).
const (
	sixSpan     = 44
	sixLastBase = 526
)

// The complete list in [350,526] for the specified check weights and
// c=b+1. TestSixCarryDistance both rederives this set and checks it.
func sixBases() [17]int {
	return [17]int{364, 394, 408, 418, 420, 434, 438, 460, 480, 492, 494, 496, 504, 506, 522, 524, 526}
}

type sixRule struct {
	b, c, span int
	weight     [sixSpan]int
}

func sixChoice(k, base int) (r sixRule) {
	if k < 1 || k > 1152 {
		panic("sixsum depth")
	}
	if base == 2 {
		// 16 divides c, 32 does not, and c>=2^7.
		r.b, r.c, r.span = 452, 464, 11
		for i := range r.span {
			pos := i
			if i >= 4 {
				pos += 4
			}
			r.weight[i] = 1 << pos
		}
		return
	}
	// Minimise an upper bound on the expected fraction of repaired
	// outputs on iid trits. Other lengths use the original spacing.
	if base == 0 {
		switch k {
		case 896:
			base = 394
		case 1024:
			base = 434
		case 1088:
			base = 460
		case 1152:
			base = 480
		default:
			base = 408
		}
	}
	verified := false
	for _, b := range sixBases() {
		if base == b {
			verified = true
			break
		}
	}
	if !verified {
		panic("unverified sixsum weights")
	}
	r.b, r.c, r.span = base, base+1, sixSpan
	a := sidonWeights()
	for i := range r.span {
		r.weight[i] = a.weights[i][1]
	}
	return
}

type sixLargest [6]int

func (v *sixLargest) add(a int) {
	if a <= v[5] {
		return
	}
	j := 5
	for j > 0 && v[j-1] < a {
		v[j] = v[j-1]
		j--
	}
	v[j] = a
}
func (v sixLargest) total() int {
	return v[0] + v[1] + v[2] + v[3] + v[4] + v[5]
}

// Let z be the signed sum of d ternary columns. On the n entries
// of the support of the left row, (2t+1)|z| <= z² + t(t+1).
func sixTrue(d, n, square int) int {
	best := n * d
	for t := 0; t <= d; t++ {
		best = min(best, (square+n*t*(t+1))/(2*t+1))
	}
	return best
}

type sixBound struct {
	first, radius, energy int
}

// first is the smallest possible sum of the six largest absolute
// residuals of a wrong candidate which passed the linear check.
func (r *sixRule) bound(n int, cost sixLargest) sixBound {
	if r.span != sixSpan {
		v := max(0, min(2*r.b, 2*r.c-1)-n)
		return sixBound{v, v - 1, v*v - 1}
	}
	h := cost.total()
	v := max(0, min(6*r.b-sixTrue(6, n, h), 6*(r.b-1)-sixTrue(5, n, h-cost[5])))
	// For nonnegative integers with sum v the minimum squared sum
	// is attained by balancing the entries as evenly as possible.
	q, d := v/6, v%6
	return sixBound{v, (v+5)/6 - 1, 6*q*q + (2*q+1)*d - 1}
}

// Test a certificate after omitting any already recovered positions.
// x entries come first, followed by w entries. Ties in the order of
// coordinates and the signs of the residuals are immaterial.
func (r *sixRule) top(x, w []float32, stride int, omit uint64) int {
	var v sixLargest
	for j := range r.span {
		if omit&(1<<j) != 0 {
			continue
		}
		i := j * stride
		v.add(sidonAbs(int(x[i])))
		v.add(sidonAbs(int(w[i])))
	}
	if r.span == sixSpan {
		return v.total()
	}
	return v[0]
}
