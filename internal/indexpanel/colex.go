//go:build !armprobe || colexprobe

package indexpanel

import "math/bits"

// ColexMode describes a fixed-cardinality binary transform. Columns
// are bits, and rows are all masks of one weight in increasing order.
type ColexMode byte

const (
	// Take the difference of two inputs at the start of each run.
	ColexPath ColexMode = iota + 1
	ColexBroom
	ColexWide
	ColexJump
	// Store each distinct signed difference once per product.
	ColexPathTable
	ColexBroomTable
	ColexWideTable
	ColexJumpTable
	// The two trees use the same single-row interpreter.
	ColexStar
	ColexTree
	// Two independent tables or one table and a stack of prefix sums.
	ColexLookup
	ColexShort
	ColexHalf
	ColexLong
)

type colexOp struct {
	from uint32 // index into output rows
	code uint32 // count (trees: destination) << 10 | difference
}

type ColexPlan struct {
	m, n, a      int
	mode         ColexMode
	ops          []colexOp
	diffs        []uint16
	lookup       []uint32
	low, high    []uint32
	split, slots int
}

const colexLimit = 22

func colexBinomial(n, k int) int {
	if n < k || k < 0 {
		return 0
	}
	v := 1
	for i := 1; i <= min(k, n-k); i++ {
		v = v * (n + 1 - i) / i
	}
	return v
}

// The rightmost changed bit is cleared. The remaining ones go into
// the least significant positions. Only called with nonempty masks.
func colexNext(x uint32) uint32 {
	r := x + (x & -x)
	return r | ((x ^ r) >> (2 + bits.TrailingZeros32(x)))
}

// PackColex validates every bit and the entire input order before
// discarding the left operand. No sorting or silent fallback. The bound
// n<=22 also makes all row offsets, binomials, and byte counts fit ARM32.
func PackColex(left []int8, m, n int, mode ColexMode) (*ColexPlan, error) {
	if mode < ColexPath || mode > ColexLong {
		return nil, ErrShape
	}
	return NewColex(n, colexWeight(left, m, n), mode)
}

// Return zero for any malformed shape, value or row order.
func colexWeight(left []int8, m, n int) int {
	if n < 2 || n > colexLimit || m < 1 || m > len(left)/n || len(left) != m*n {
		return 0
	}
	a := 0
	for _, v := range left[:n] {
		a += int(v)
	}
	if a < 1 || 2*a > n || m != colexBinomial(n, a) {
		return 0
	}
	mask := uint32(1)<<a - 1
	for i := range m {
		for j, v := range left[n*i : n*(i+1)] {
			if v != int8(mask>>j&1) {
				return 0
			}
		}
		mask = colexNext(mask)
	}
	return a
}

// NewColex constructs the transform from its mathematical definition,
// without first materializing a binary matrix.
func NewColex(n, a int, mode ColexMode) (*ColexPlan, error) {
	if n < 2 || n > colexLimit || a < 1 || a > n/2 || mode < ColexPath || mode > ColexLong {
		return nil, ErrShape
	}
	p := &ColexPlan{n: n, a: a, m: colexBinomial(n, a), mode: mode}
	switch {
	case mode <= ColexJumpTable:
		p.runs()
	case mode <= ColexTree:
		p.tree()
	default:
		p.splitTables()
	}
	return p, nil
}

func (p *ColexPlan) Rows() int { return p.m }

// n, a and mode fit in one byte each. Dimensions implied by these
// fields need not be stored a second time in the serialized image.
func (p *ColexPlan) Bytes() int {
	return 3 + 8*len(p.ops) + 2*len(p.diffs) + 4*(len(p.lookup)+len(p.low)+len(p.high))
}
func (p *ColexPlan) WorkLen4() int {
	if p.mode >= ColexLookup {
		return 2 * p.slots
	}
	return 4 * len(p.diffs)
}

// One extra difference relative to the broom. For a,q>=3 this is
// optimal among the prescribed consecutive suffix intervals. A tie
// selects the smallest jump. Elsewhere we use the broom unchanged.
func colexJump(a, q int) int {
	if a < 3 || q < 3 {
		return 1
	}
	best, t := a*q+1, 1
	for step := 2; step <= min(a, q-1); step++ {
		d := 0
		for k := step; k <= min(q, a+1); k++ {
			g := k*(k+1)/2 - max(0, k-a)
			d = max(d, g-(k-step)*(step-1)+(q-k)*(k-1))
		}
		if d < best {
			best, t = d, step
		}
	}
	return t
}

// In the block of rows with largest selected column x, group by the
// largest missing column b<x. The free prefix has x−a holes among b
// columns. Fill b and remove y in (b,x] to obtain a consecutive suffix
// of the group with missing column y (the previous block for y=x).
func (p *ColexPlan) runs() {
	n, a := p.n, p.a
	save := p.mode >= ColexPathTable
	jump := 1
	if p.mode == ColexJump || p.mode == ColexJumpTable {
		jump = colexJump(a, n-a)
	}
	var ids [colexLimit * colexLimit]byte
	var end [colexLimit]int
	p.ops = make([]colexOp, 0, a*(n-a))
	if save {
		size := n - 1
		if jump > 1 {
			size++
		}
		if p.mode == ColexWideTable {
			size = a * (n - a)
		}
		p.diffs = make([]uint16, 0, size)
	}
	at := 1
	for x := a; x < n; x++ {
		end[x] = at
		for b := x - 1; b >= x-a; b-- {
			y := b + 1
			switch p.mode {
			case ColexBroom, ColexBroomTable, ColexJump, ColexJumpTable:
				y = max(y, a)
				if b == a && x >= a+jump {
					y = a + jump
				}
			case ColexWide, ColexWideTable:
				y = x
			}
			count := colexBinomial(b, x-a)
			id := uint32(y<<5 | b)
			if save {
				k := y*colexLimit + b
				if ids[k] == 0 {
					p.diffs = append(p.diffs, uint16(id))
					ids[k] = byte(len(p.diffs))
				}
				id = uint32(ids[k] - 1)
			}
			p.ops = append(p.ops, colexOp{uint32(end[y] - count), uint32(count)<<10 | id})
			at += count
			end[b] = at
		}
	}
}

func colexSeed(dst []int32, b []int8, a int) {
	var sum [4]int32
	for i := range a {
		row := (*[4]int8)(b[i*4:])
		for j := range 4 {
			sum[j] += int32(row[j])
		}
	}
	*(*[4]int32)(dst) = sum
}

func colexDiff(b []int8, code uint32) (d [4]int32) {
	u := (*[4]int8)(b[(code>>5&31)*4:])
	v := (*[4]int8)(b[(code&31)*4:])
	for j := range 4 {
		d[j] = int32(u[j]) - int32(v[j])
	}
	return
}

func (p *ColexPlan) runsGo(dst []int32, b []int8, w []uint32) {
	for i, code := range p.diffs {
		d := colexDiff(b, uint32(code))
		for j, x := range d {
			w[4*i+j] = uint32(x)
		}
	}
	at := 4
	for _, op := range p.ops {
		var d [4]int32
		if len(p.diffs) == 0 {
			d = colexDiff(b, op.code)
		} else {
			q := (*[4]uint32)(w[(op.code&1023)*4:])
			for j := range 4 {
				d[j] = int32(q[j])
			}
		}
		count := int(op.code >> 10)
		if p.mode == ColexStar || p.mode == ColexTree {
			at = count * 4
			count = 1
		}
		from := int(op.from) * 4
		for range count {
			src := (*[4]int32)(dst[from:])
			out := (*[4]int32)(dst[at:])
			out[0], out[1], out[2], out[3] = src[0]+d[0], src[1]+d[1], src[2]+d[2], src[3]+d[3]
			from += 4
			at += 4
		}
	}
}

func (p *ColexPlan) Mul4(dst []int32, b []int8, w []uint32) error   { return p.mul(dst, b, w, true) }
func (p *ColexPlan) MulGo4(dst []int32, b []int8, w []uint32) error { return p.mul(dst, b, w, false) }
func (p *ColexPlan) mul(dst []int32, b []int8, w []uint32, native bool) error {
	if p == nil || p.m < 1 || len(dst) != 4*p.m || len(b) != 4*p.n || len(w) < p.WorkLen4() {
		return ErrShape
	}
	if p.mode >= ColexLookup {
		p.cross(dst, b, w, native)
		return nil
	}
	colexSeed(dst, b, p.a)
	if !native || !p.nativeRuns(dst, b, w) {
		p.runsGo(dst, b, w)
	}
	return nil
}
