//go:build !armprobe || shelfprobe

package indexpanel

import "math/bits"

// ShelfMode separates three choices: width of the low set, whether
// complement pairs share a table, and whether high masks have a tape.
type ShelfMode byte

const (
	ShelfFull ShelfMode = iota + 1 // same width as Shelf13, without complement folding
	ShelfTape                      // one extra byte per high mask
	Shelf11
	Shelf12
	Shelf13
)

const (
	shelfReverse = 1 << 24
	shelfSingle  = 1 << 25
)

type ShelfPlan struct {
	n, a, m, p    int
	slots, blocks int
	low, high     []uint32
	tape          []byte
}

func PackShelf(left []int8, m, n int, mode ShelfMode) (*ShelfPlan, error) {
	return NewShelf(n, colexWeight(left, m, n), mode)
}

// NewShelf enumerates the exact same rows as NewColex. The first two
// levels are needed only to build the remaining low table. Reusing
// those p+1 entries for the high stack keeps the whole 13-bit folded
// table, including that stack, within 4096 four-lane int16 vectors.
func NewShelf(n, a int, mode ShelfMode) (*ShelfPlan, error) {
	if n < 6 || n > colexLimit || a < 3 || a > n/2 || mode < ShelfFull || mode > Shelf13 {
		return nil, ErrShape
	}
	p := min(n-1, [...]int{13, 13, 11, 12, 13}[mode-ShelfFull])
	maxK := min(a, p/2)
	if mode == ShelfFull {
		maxK = a
	}
	limit := min(n-p, a)
	plan := &ShelfPlan{n: n, a: a, m: colexBinomial(n, a), p: p, slots: 1}
	var start [12]int
	plan.low = make([]uint32, 0, maxK*(2*p+1-maxK)/2)
	for k := 1; k <= maxK; k++ {
		start[k] = plan.slots
		for x := k - 1; x < p; x++ {
			nrows := colexBinomial(x, k-1)
			plan.low = append(plan.low, uint32(start[k-1]|nrows<<13|x<<24))
			plan.slots += nrows
		}
	}
	plan.high = make([]uint32, limit+1)
	for j := 0; j <= limit; j++ {
		plan.blocks += colexBinomial(n-p, j)
		k := a - j
		var flags uint32
		if k > maxK {
			k = p - k
			flags |= shelfReverse
		}
		if k == 1 {
			flags |= shelfSingle
		}
		plan.high[j] = flags | uint32(start[k]) | uint32(colexBinomial(p, k))<<13
	}
	if mode == ShelfTape {
		plan.tape = make([]byte, 0, plan.blocks)
		// Independent explicit enumeration for the taped control.
		for z := 0; z < 1<<(n-p); z++ {
			j := bits.OnesCount(uint(z))
			if j <= a {
				x := bits.TrailingZeros32(uint32(z)) & 15
				plan.tape = append(plan.tape, byte(j|x<<4))
			}
		}
	}
	return plan, nil
}

func (p *ShelfPlan) Rows() int     { return p.m }
func (p *ShelfPlan) Bytes() int    { return 3 + 4*(len(p.low)+len(p.high)) + len(p.tape) }
func (p *ShelfPlan) WorkLen4() int { return 2 * p.slots }

// If already at weight a, an increment of 1 might enumerate heavier
// masks. Add the least significant set bit instead. Adding 2^s removes
// exactly x-s ones, where x is the new least significant set bit.
func shelfNext(mask uint32, level, previous, a int) (uint32, int, int) {
	s := 0
	if level == a {
		s = previous
	}
	mask += 1 << s
	x := bits.TrailingZeros32(mask)
	return mask, level + 1 + s - x, x
}

func (p *ShelfPlan) Mul4(dst []int32, b []int8, w []uint32) error   { return p.mul(dst, b, w, true) }
func (p *ShelfPlan) MulGo4(dst []int32, b []int8, w []uint32) error { return p.mul(dst, b, w, false) }
func (p *ShelfPlan) mul(dst []int32, b []int8, w []uint32, native bool) error {
	if p == nil || p.m == 0 || len(dst) != 4*p.m || len(b) != 4*p.n || len(w) < p.WorkLen4() {
		return ErrShape
	}
	if native && p.nativeShelf(dst, b, w) {
		return nil
	}
	colexWrite(w, 0, [4]int32{})
	at := 1
	for _, op := range p.low {
		l := int(op >> 13 & 2047)
		colexExtend(w, at, int(op&8191), l, b, int(op>>24))
		at += l
	}
	// When reading a complement use total minus the reversed low
	// table. The high stack always holds the unadjusted high sum.
	var total [4]int32
	if p.high[0]&shelfReverse != 0 {
		for i := range p.p {
			for lane, v := range (*[4]int8)(b[4*i:]) {
				total[lane] += int32(v)
			}
		}
	}
	var mask uint32
	j, x := 0, 0
	at = 0
	for i := 0; i < p.blocks; i++ {
		if p.tape != nil {
			j, x = int(p.tape[i]&15), int(p.tape[i]>>4)
		} else if i != 0 {
			mask, j, x = shelfNext(mask, j, x, p.a)
		}
		if j > 0 {
			colexExtend(w, j, j-1, 1, b, p.p+x)
		}
		high := colexRead(w, j)
		op := p.high[j]
		l := int(op >> 13 & 2047)
		back := op&shelfReverse != 0
		if back {
			for lane := range high {
				high[lane] += total[lane]
			}
		}
		for pos := range l {
			row := pos
			if back {
				row = l - 1 - pos
			}
			var low [4]int32
			if op&shelfSingle != 0 {
				for lane, v := range (*[4]int8)(b[4*row:]) {
					low[lane] = int32(v)
				}
			} else {
				low = colexRead(w, int(op&8191)+row)
			}
			out := (*[4]int32)(dst[at:])
			for lane := range high {
				if back {
					out[lane] = high[lane] - low[lane]
				} else {
					out[lane] = high[lane] + low[lane]
				}
			}
			at += 4
		}
	}
	return nil
}
