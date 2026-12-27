//go:build !armprobe || stepsprobe

package indexpanel

// StepSearch describes whether a prefix of a mixed-radix product was
// proved. If not, the caller keeps the original pricing guarantees.
type StepSearch struct {
	ParentSearch
	Recognized     bool
	Digits, Blocks int
}

func stepAnd(a, b shiftMask) shiftMask { return shiftMask{a[0] & b[0], a[1] & b[1]} }

// d_i is the XOR against value 0. A bit occurring at every i>0
// singles out 0. A bit occurring exactly once singles out its row.
// A single bit can distinguish both values of a binary digit.
func stepMarkers(x []shiftMask, stride, radix int, allowed shiftMask) (shiftMask, bool) {
	if radix > 129 || radix < 2 {
		return shiftMask{}, false
	}
	var seen, twice shiftMask
	all := allowed
	for i := 1; i < radix; i++ {
		d := stepAnd(shiftXor(x[stride*i], x[0]), allowed)
		for j := range d {
			all[j] &= d[j]
			twice[j] |= seen[j] & d[j]
			seen[j] |= d[j]
		}
	}
	single := shiftXor(seen, twice)
	count := 0
	if all != (shiftMask{}) {
		count++
	}
	for i := 1; i < radix; i++ {
		if stepAnd(shiftXor(x[stride*i], x[0]), single) != (shiftMask{}) {
			count++
		}
	}
	return seen, count+1 >= radix
}

// At entry, unassigned bits are constant within each stride-long
// block. Enforce that invariant for the next digit by checking only
// block boundaries. The final block may be truncated.
func stepDigit(x []shiftMask, stride int, allowed shiftMask) (int, shiftMask, bool) {
	n := 1 + (len(x)-1)/stride
	if _, ok := stepMarkers(x, stride, n, allowed); ok {
		return n, shiftMask{}, true
	}
	reset := stepAnd(shiftXor(x[stride], x[0]), allowed)
	if reset == (shiftMask{}) {
		return 0, allowed, false
	}
	for r := 2; r < n && r <= 129; r++ {
		if stepAnd(shiftXor(x[stride*r], x[0]), reset) != (shiftMask{}) {
			continue
		}
		if r+1 < n && stepAnd(shiftXor(x[stride*(r+1)], x[stride]), reset) != (shiftMask{}) {
			continue
		}
		cols, ok := stepMarkers(x, stride, r, allowed)
		if !ok {
			return 0, allowed, false
		}
		rest := shiftXor(allowed, cols)
		pos := 0
		for i := 1; i < n; i++ {
			pos++
			if pos == r {
				pos = 0
			}
			if i >= r && stepAnd(shiftXor(x[i*stride], x[(i-r)*stride]), cols) != (shiftMask{}) {
				return 0, allowed, false
			}
			if pos != 0 && stepAnd(shiftXor(x[i*stride], x[(i-1)*stride]), rest) != (shiftMask{}) {
				return 0, allowed, false
			}
		}
		return r, rest, true
	}
	return 0, allowed, false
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
	// Each digit uses r-1 distinct marker columns and each block
	// takes at most four records. No row-sized choice array is needed.
	var steps [1 + 4*128]shiftMatch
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
			n := 1
			if c.length == 1 {
				n = min(stride, len(x)-t)
			}
			for range n {
				steps[used] = c
				used++
			}
		}
		stride *= r
	}
	check.Recognized = true
	check.ParentSearch = ParentSearch{Bytes: total.size, Adds: total.adds, Lower: total.size, LowerAdds: total.adds}
	return shiftEncodeOrdered(x, k, steps[:used], total.size, true), check
}

// PackSteps recognizes digit indicators, optional complements and
// arbitrary additional functions of a single digit. Unrecognized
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
