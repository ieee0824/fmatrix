package factorgrid

import "math/bits"

// A band requests all subset sizes in [lo,hi] from one fixed-weight
// layer. The same interval can be a child output and a parent sum.
// Values are stored by decreasing size, in colex order within a size.
type degreeBand struct {
	k, weight, lo, hi             int
	order, values, spare, control int
	downAdds, upAdds              int
}

const maxBandInt = int(^uint(0) >> 1)
const maxBandWords = maxBandInt / 8

// Check the full word product before division. The previous value
// and the quotient can both fit even when their intermediate does not.
func nextCombination(c, n, t int) (int, bool) {
	hi, lo := bits.Mul(uint(c), uint(n-t+1))
	if hi >= uint(t) {
		return 0, false
	}
	q, _ := bits.Div(hi, lo, uint(t))
	if q > uint(maxBandWords) {
		return 0, false
	}
	return int(q), true
}

func bandChoose(n, t int) (int, bool) {
	c := 1
	for j := 1; j <= t; j++ {
		var ok bool
		c, ok = nextCombination(c, n, j)
		if !ok {
			return 0, false
		}
	}
	return c, true
}

func (b degreeBand) work() int { return b.values + b.spare + b.control }

// A prefix through u uses sum_{j=0}^u (H_a-H_j-H_{a-j-1})
// additions, where H_j counts subsets up to size j and a=weight.
// Removing levels below lo saves (k-a) H_{lo-1}. Transposition
// changes the addition count by outputs minus inputs.
func planBand(k, a, lo, hi int) (degreeBand, bool) {
	var b degreeBand
	if a < 1 || a > k/2 || a > bits.UintSize/2 || lo < 0 || hi < lo || hi > a {
		return b, false
	}
	var c [bits.UintSize/2 + 1]int
	c[0] = 1
	for j := 1; j <= a; j++ {
		var ok bool
		c[j], ok = nextCombination(c[j-1], k, j)
		if !ok {
			return b, false
		}
	}
	b.k, b.weight, b.lo, b.hi, b.order = k, a, lo, hi, c[a]
	if lo == a {
		b.values = b.order
		return b, true
	}
	if hi == 0 {
		b.values = 1
		b.downAdds = b.order - 1
		return b, true
	}
	b.control = 3*(a+1) + 2*(hi+1)
	if hi < a {
		first, ok := bandChoose(k-1, hi)
		last, valid := bandChoose(k-a+hi, hi)
		if !ok || !valid {
			return b, false
		}
		b.spare = first - last
	}
	// Sum (hi-j+1)*(C(k,a-j)-C(k,j)) and subtract the part
	// below lo. The positive prefix alone can overflow an int.
	// Two words suffice: its magnitude is at most (a+1)^2*C(k,a).
	// Collect the positive terms first, then subtract. The final
	// result is a count, so this sequence never borrows past zero.
	var high, low uint
	for j := 0; j <= hi; j++ {
		h, l := bits.Mul(uint(hi-j+1), uint(c[a-j]))
		var carry uint
		low, carry = bits.Add(low, l, 0)
		high += h + carry
	}
	for j := 0; j <= hi; j++ {
		weight := hi - j + 1
		if j < lo {
			weight += k - a
		} else {
			if c[j] > maxBandWords-b.work() {
				return b, false
			}
			b.values += c[j]
		}
		h, l := bits.Mul(uint(weight), uint(c[j]))
		var borrow uint
		low, borrow = bits.Sub(low, l, 0)
		high -= h + borrow
	}
	if high != 0 || low > uint(maxBandInt) {
		return b, false
	}
	b.downAdds = int(low)
	if b.values > b.order && b.downAdds > maxBandInt-(b.values-b.order) {
		return b, false
	}
	b.upAdds = b.downAdds + (b.values - b.order)
	return b, b.upAdds >= 0
}
