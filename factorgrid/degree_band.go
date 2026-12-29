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
	b.control = 3*(a+1) + 3*(hi+1)
	if hi < a {
		first, ok := bandChoose(k-1, hi)
		last, valid := bandChoose(k-a+hi, hi)
		if !ok || !valid {
			return b, false
		}
		b.spare = first - last
	}
	add := 0
	for j := 0; j <= hi; j++ {
		delta := c[a-j] - c[j]
		if delta > 0 && add > maxBandInt-delta {
			return b, false
		}
		add += delta
		if add > maxBandInt-b.downAdds {
			return b, false
		}
		b.downAdds += add
		if j >= lo {
			if c[j] > maxBandWords-b.work() {
				return b, false
			}
			b.values += c[j]
		}
	}
	for j := 0; j < lo; j++ {
		if c[j] > b.downAdds/(k-a) {
			return b, false
		}
		b.downAdds -= (k - a) * c[j]
	}
	if b.values > b.order && b.downAdds > maxBandInt-(b.values-b.order) {
		return b, false
	}
	b.upAdds = b.downAdds + (b.values - b.order)
	return b, b.upAdds >= 0
}
