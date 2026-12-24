// Package colpair groups columns of a sparse matrix into disjoint pairs.
// The pairing is shared by every row and depends only on the nonzero
// positions of the left operand, not the right vector or the values.
package colpair

import (
	"errors"
	"math"
)

var ErrShape = errors.New("colpair: invalid shape, order or sparse columns")

// Order determines which columns get first choice of a partner.
type Order uint8

const (
	// Adjacent pairs consecutive active columns in their original order.
	Adjacent Order = iota
	// SmallFirst processes rows in nondecreasing order of support size.
	// It simultaneously minimizes the record count of every row when
	// any two row supports are disjoint or one contains the other.
	SmallFirst
	// Refine separates columns by row membership, largest rows first,
	// then pairs them in reverse split order. It preserves the guarantee
	// of SmallFirst and pairs identical supports before distinct ones.
	Refine
)

// Pair contains zero-based column indices. Only the final Second may
// be -1, for an odd number of active columns.
type Pair struct{ First, Second int32 }

// Plan uses every active column once. A row uses one record per pair
// it touches. RowBound is the sum of ceil(row nonzeros/2), a certificate
// of optimality whenever Records == RowBound, even for crossing rows.
type Plan struct {
	Pairs                       []Pair
	Active                      int
	Nonzeros, Records, RowBound int64
}

// Bound transient dense staging to 4 KiB on 32-bit CPUs.
const scanWindow = 1024

type matrix struct {
	data                   []int8
	columns, ends, scratch []int
	m, k, span             int
	rowCounts              []int32
}

func valid(m, k int, order Order) bool {
	return m > 0 && k > 0 && m <= math.MaxInt32 && k <= math.MaxInt32 &&
		m <= math.MaxInt/4 && k < math.MaxInt/4 && order <= Refine &&
		(order != Refine || k < math.MaxInt/20)
}

// Dense plans an m by k row-major signed byte matrix in O(m*k) time.
// Storage including the plan is O(m+k), without a sparse copy.
func Dense(a []int8, m, k int, order Order) (Plan, error) {
	if !valid(m, k, order) || len(a)/k != m || len(a)%k != 0 {
		return Plan{}, ErrShape
	}
	span := min(k, scanWindow)
	return matrix{data: a, scratch: make([]int, span), m: m, k: k, span: span}.plan(order), nil
}

// Sparse takes strictly increasing nonzero column positions per row,
// with cumulative exclusive row ends. It runs in O(m+k+len(columns))
// time using O(m+k) storage, including the plan.
func Sparse(columns, ends []int, k int, order Order) (Plan, error) {
	if !valid(len(ends), k, order) || ends[len(ends)-1] != len(columns) {
		return Plan{}, ErrShape
	}
	lo := 0
	for _, hi := range ends {
		if hi < lo || hi > len(columns) {
			return Plan{}, ErrShape
		}
		prev := -1
		for _, j := range columns[lo:hi] {
			if j <= prev || j >= k {
				return Plan{}, ErrShape
			}
			prev = j
		}
		lo = hi
	}
	return matrix{columns: columns, ends: ends, m: len(ends), k: k, span: k}.plan(order), nil
}

// A dense row reuses one index buffer. Its lifetime ends at the next
// chunk call. A CSR row returns its entire column segment directly.
func (a matrix) chunk(i, base int) []int {
	if a.data != nil {
		row := a.data[i*a.k : (i+1)*a.k]
		return positions(a.scratch, row[base:min(base+a.span, a.k)], base)
	}
	lo := 0
	if i != 0 {
		lo = a.ends[i-1]
	}
	return a.columns[lo:a.ends[i]]
}

func scalarPositions(dst []int, src []int8, base int) []int {
	n := 0
	for j, v := range src {
		if v != 0 {
			dst[n] = base + j
			n++
		}
	}
	return dst[:n]
}

type planner struct {
	Plan
	// 0 = inactive, -1 = available, positive = one-based pair index.
	slot       []int32
	head, link []int32
}

func (a matrix) plan(order Order) Plan {
	p := planner{slot: make([]int32, a.k)}
	if order != Adjacent {
		p.head = make([]int32, a.k+1)
		p.link = make([]int32, a.m)
	}
	// Prepend backwards to keep the input order for ties.
	for i := a.m - 1; i >= 0; i-- {
		n := 0
		for base := 0; base < a.k; base += a.span {
			r := a.chunk(i, base)
			n += len(r)
			for _, j := range r {
				if p.slot[j] == 0 {
					p.Active++
					p.slot[j] = -1
				}
			}
		}
		p.Nonzeros += int64(n)
		p.RowBound += int64((n + 1) / 2)
		if order != Adjacent && (n >= 2 || (order == Refine && n == 1)) {
			p.link[i], p.head[n] = p.head[n], int32(i+1)
		}
	}
	if p.Active == 0 {
		return p.Plan
	}
	p.Pairs = make([]Pair, 0, (p.Active+1)/2)
	if order == SmallFirst {
		p.smallFirst(a)
	} else if order == Refine {
		p.refine(a)
	}
	var pending int32 = -1
	for j, v := range p.slot {
		if v < 0 {
			pending = p.match(pending, int32(j))
		}
	}
	if pending >= 0 {
		p.match(pending, -1)
	}
	seen := make([]int32, len(p.Pairs))
	for i := range a.m {
		n := 0
		for base := 0; base < a.k; base += a.span {
			for _, j := range a.chunk(i, base) {
				q := p.slot[j] - 1
				if seen[q] != int32(i+1) {
					seen[q] = int32(i + 1)
					n++
				}
			}
		}
		p.Records += int64(n)
		if a.rowCounts != nil {
			a.rowCounts[i] = int32(n)
		}
	}
	return p.Plan
}

func (p *planner) match(first, second int32) int32 {
	if first < 0 {
		return second
	}
	p.Pairs = append(p.Pairs, Pair{first, second})
	p.slot[first] = int32(len(p.Pairs))
	if second >= 0 {
		p.slot[second] = int32(len(p.Pairs))
	}
	return -1
}

func (p *planner) smallFirst(a matrix) {
	for _, h := range p.head {
		for i := int(h) - 1; i >= 0; i = int(p.link[i]) - 1 {
			var pending int32 = -1
			for base := 0; base < a.k; base += a.span {
				for _, j := range a.chunk(i, base) {
					if p.slot[j] < 0 {
						pending = p.match(pending, int32(j))
					}
				}
			}
			// Leave a lone column available to the next containing row.
		}
	}
}
