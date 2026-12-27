//go:build !armprobe || stepsprobe

package indexpanel

import "math/bits"

// StepSearch describes whether a prefix of a mixed-radix product was
// proved. If not, the caller keeps the original pricing guarantees.
type StepSearch struct {
	ParentSearch
	Recognized     bool
	Digits, Blocks int
}

func stepAnd(a, b shiftMask) shiftMask { return shiftMask{a[0] & b[0], a[1] & b[1]} }

// The first r-1 nonzero differences are independent. The first
// change of the next digit has disjoint support, hence also increases
// rank. The next row repeats the first change on top of it.
func stepRadix(x []shiftMask, stride, n int, allowed shiftMask) int {
	var basis [128]shiftMask
	for i := 1; i < n; i++ {
		v := stepAnd(shiftXor(x[i*stride], x[0]), allowed)
		for {
			if v == (shiftMask{}) {
				return i - 1
			}
			j := bits.TrailingZeros64(v[0])
			if j == 64 {
				j += bits.TrailingZeros64(v[1])
			}
			if basis[j] == (shiftMask{}) {
				basis[j] = v
				break
			}
			v = shiftXor(v, basis[j])
		}
	}
	return n
}

// A final digit can absorb a single truncated block from a higher
// digit. Otherwise check the inferred radix against the entire input.
// Higher digits can change only at the start of a radix-long group.
func stepDigit(x []shiftMask, stride int, allowed shiftMask) (int, shiftMask, bool) {
	n := 1 + (len(x)-1)/stride
	r := stepRadix(x, stride, n, allowed)
	if r < 2 {
		return 0, allowed, false
	}
	if r == n {
		return r, shiftMask{}, true
	}
	var cols shiftMask
	for i := 1; i < r; i++ {
		d := stepAnd(shiftXor(x[i*stride], x[0]), allowed)
		cols[0] |= d[0]
		cols[1] |= d[1]
	}
	rest := shiftXor(allowed, cols)
	pos := 0
	for i := r; i < n; i++ {
		if stepAnd(shiftXor(x[i*stride], x[(i-r)*stride]), cols) != (shiftMask{}) {
			return 0, allowed, false
		}
		if pos != 0 && stepAnd(shiftXor(x[i*stride], x[(i-1)*stride]), rest) != (shiftMask{}) {
			return 0, allowed, false
		}
		pos++
		if pos == r {
			pos = 0
		}
	}
	return r, rest, true
}

// A block beginning at d*stride cannot be crossed by any legal
// period-one or period-two match. The cheapest parent for this first
// row is obtained by changing only the digit d. It extends through
// the end of the block, so the only alternative is ALL literals.
func stepBlock(x []shiftMask, t, stride int) (shiftMatch, shiftPrice) {
	length := min(stride, len(x)-t)
	if length == 1 {
		return shiftMatch{length: 1}, shiftLiteralPrice(x[t])
	}
	from, weight := 0, shiftWeight(x[t])
	for p := 0; p < t; p += stride {
		w := shiftWeight(shiftXor(x[t], x[p]))
		if w < weight {
			from, weight = p, w
		}
	}
	c, cost := shiftPriceOf(x, t, shiftMatch{from: uint16(from), length: uint16(length)}, true)
	// Rows are distinct, so among the other length-1 rows at most
	// one can be empty. With at least five rows literals lose strictly.
	if length <= 4 {
		var direct shiftPrice
		for _, v := range x[t : t+length] {
			direct = direct.plus(shiftLiteralPrice(v))
		}
		if direct.less(cost) {
			return shiftMatch{length: 1}, direct
		}
	}
	return c, cost
}

func stepPlan(x []shiftMask, k int) (*TranslatePlan, StepSearch) {
	// A digit of radix r contributes r-1 blocks and uses at least
	// r-1 previously unused columns. Store just one choice per block.
	var steps [1 + 128]shiftMatch
	steps[0].length = 1
	used := 1
	total := shiftLiteralPrice(x[0])
	check := StepSearch{Blocks: 1}
	allowed := shiftMask{^uint64(0), ^uint64(0)}
	for stride := 1; stride < len(x); {
		r, remaining, ok := stepDigit(x, stride, allowed)
		if !ok {
			return nil, StepSearch{}
		}
		allowed = remaining
		check.Digits++
		check.Blocks += r - 1
		for t := stride; t < r*stride; t += stride {
			c, cost := stepBlock(x, t, stride)
			total = total.plus(cost)
			if c.length == 1 {
				c.from = uint16(min(stride, len(x)-t) - 1)
			}
			steps[used] = c
			used++
		}
		stride *= r
	}
	check.Recognized = true
	check.ParentSearch = ParentSearch{Bytes: total.size, Adds: total.adds, Lower: total.size, LowerAdds: total.adds}
	return shiftEncodeOrdered(x, k, steps[:used], total.size, true), check
}

// PackSteps recognizes digits with affinely independent binary
// labels. Each column may depend on one digit only. Unrecognized
// inputs take the same route as PackPriced with period 2.
func PackSteps(a []int8, m, k, probes int) (*TranslatePlan, StepSearch, error) {
	if probes < -1 {
		return nil, StepSearch{}, ErrShape
	}
	x, err := shiftRows(a, m, k)
	if err != nil {
		return nil, StepSearch{}, err
	}
	p, result := stepPlan(x, k)
	if result.Recognized {
		return p, result, nil
	}
	choice, fallback := priceAll(x, 2, probes)
	return shiftEncode(x, k, choice, fallback.Bytes), StepSearch{ParentSearch: fallback}, nil
}
