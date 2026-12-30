package factorgrid

import (
	"errors"
	"unsafe"
)

// A MergeTree evaluates a general integer matrix by sharing the partial
// inner products that have equal coefficients over a piece of one axis.
// No labels, factorization or nonzero pattern are required.
type MergeTree struct {
	lower     int
	certified bool
	guarded   bool
	pairs     int32
	core      *MergeCoreStats
	program   linearProgram
	reverse   bool
}

type MergeMode uint8

const (
	// MergeBalanced splits each interval as evenly as possible.
	MergeBalanced MergeMode = iota
	// MergePrefix attaches one additional coordinate at a time.
	MergePrefix
	// MergeIntervals minimizes additions over all ordered binary trees
	// whose leaves are in input order. It shares exact coefficient classes.
	MergeIntervals
	// MergeGreedy joins the cheapest adjacent pair in linear time
	// and space in the dense input size. Available in CompileMerge.
	// For a matrix without zeros the addition count in the built
	// orientation is at most twice the optimal interval price.
	MergeGreedy
	// MergeGuarded selects the boundary with fewest disagreements
	// between histories of repeated pairs. GuardBounds certifies
	// optimality whenever the returned count meets its lower bound.
	MergeGuarded
	// MergeCores is exact. Commit all zero-excess cuts before
	// running the cubic interval optimizer on each remaining piece.
	MergeCores
	// MergeWaves uses the same exact decomposition as MergeCores.
	// Its prepass runs in linear time on triples. It also computes
	// the earliest round of every zero-excess separation.
	MergeWaves
)

// With ByRows false, leaves correspond to columns and the program runs
// from the leaves to the root. ByRows interchanges the axes and executes
// the transposed program to compute the same matrix product.
type MergeOptions struct {
	Mode   MergeMode
	ByRows bool
	// Gates limits the number of scalar expressions. Zero means 2^20.
	Gates int
	// For MergeIntervals, Checks caps nonzeros + d + (d³-d)/6,
	// where d is the number of leaves. For MergeGreedy, Checks
	// caps m*n. For MergeGuarded, Checks caps m+n+nonzeros.
	// MergeCores or MergeWaves also counts the candidate splits of the remaining intervals.
	// Zero means 2^26.
	Checks uint64
}

// ErrMergeLimit indicates that the requested compilation exceeds its budget.
var ErrMergeLimit = errors.New("factorgrid: merge tree exceeds compilation limit")

func (p *MergeTree) Rows() int {
	if p.reverse {
		return len(p.program.in)
	}
	return len(p.program.out)
}
func (p *MergeTree) Cols() int {
	if p.reverse {
		return len(p.program.out)
	}
	return len(p.program.in)
}
func (p *MergeTree) WorkLen() int { return p.program.work }
func (p *MergeTree) RetainedBytes() uint64 {
	size := uint64(unsafe.Sizeof(*p)) + p.program.payload()
	if p.core != nil {
		size += uint64(unsafe.Sizeof(*p.core))
	}
	return size
}
func (p *MergeTree) Stats() Stats          { return p.stats(false) }
func (p *MergeTree) TransposeStats() Stats { return p.stats(true) }
func (p *MergeTree) stats(tr bool) Stats {
	s := p.program.stats(p.reverse != tr)
	s.CoreRows, s.CoreCols = p.Rows(), p.Cols()
	return s
}

// Mul computes y=A*x for row-major operands, modulo 2^64. Use WorkLen
// disjoint words. The two operands must be disjoint or coincide exactly.
func (p *MergeTree) Mul(y, x []int64, width int, w []int64) error {
	return p.apply(y, x, width, w, false)
}

// MulTranspose computes y=A^T*x under the same storage contract.
func (p *MergeTree) MulTranspose(y, x []int64, width int, w []int64) error {
	return p.apply(y, x, width, w, true)
}
func (p *MergeTree) apply(y, x []int64, width int, w []int64, tr bool) error {
	if p == nil || p.Rows() == 0 || p.Cols() == 0 || len(x) == 0 || len(y) == 0 {
		return ErrShape
	}
	if len(x) != len(y) && &x[0] == &y[0] {
		return ErrShape
	}
	return p.program.apply(y, x, width, w, p.reverse != tr)
}

// Each input class is an integer in [0,n], with zero reserved.
// Group by left ID, then use a direct-address array for the right ID.
// The first input slice can be overwritten after the lists are built.
type mergeZip struct{ head, next, mark, index []int }

func newMergeZip(n int) mergeZip {
	return mergeZip{make([]int, n+1), make([]int, n), make([]int, n+1), make([]int, n+1)}
}

func (z *mergeZip) combine(left, right []int, first func(class, j, x, y int)) {
	for j, x := range left {
		z.next[j] = z.head[x]
		z.head[x] = j + 1
	}
	count := 0
	clear(z.mark)
	for x, head := range z.head {
		z.head[x] = 0
		for h := head; h > 0; h = z.next[h-1] {
			j := h - 1
			y := right[j]
			if x == 0 && y == 0 {
				left[j] = 0
				continue
			}
			if z.mark[y] != x+1 {
				z.mark[y] = x + 1
				count++
				z.index[y] = count
				first(count, j, x, y)
			}
			left[j] = z.index[y]
		}
	}
}

type mergeBlock struct {
	id     []int
	values []wire
}

type mergeSource struct {
	data                          []int64
	leaves, outputs, step, stride int
}

func (s *mergeSource) classes(i int, out []int, first func(int, int64)) {
	get := func(j int) uint64 { return uint64(s.data[i*s.step+j*s.stride]) }
	order := linearOrder(s.outputs, get)
	var prev uint64
	count := 0
	for _, j := range order {
		k := get(j)
		if k != prev {
			count++
			if first != nil {
				first(count, int64(k))
			}
			prev = k
		}
		out[j] = count
	}
}

type mergeBuild struct {
	linearBuilder
	mergeSource
	zip   mergeZip
	pool  []mergeBlock
	buf   []wire
	split []int
}

func (b *mergeBuild) leaf(i int) mergeBlock {
	var z mergeBlock
	if j := len(b.pool); j > 0 {
		z = b.pool[j-1]
		b.pool = b.pool[:j-1]
	} else {
		z = mergeBlock{make([]int, b.outputs), make([]wire, b.outputs+1)}
	}
	b.classes(i, z.id, func(class int, v int64) { z.values[class] = b.scale(wire(i+1), v) })
	return z
}
func (b *mergeBuild) join(x, y mergeBlock) mergeBlock {
	b.zip.combine(x.id, y.id, func(k, j, i, l int) { b.buf[k] = b.add(x.values[i], y.values[l]) })
	x.values, b.buf = b.buf, x.values
	b.pool = append(b.pool, y)
	return x
}

func (b *mergeBuild) walk(lo, hi int) mergeBlock {
	if lo+1 == hi {
		return b.leaf(lo)
	}
	t := lo + (hi-lo)/2
	if b.split != nil {
		t = b.split[lo*b.leaves+hi-1]
	}
	// Build the larger child first. At each retained sibling the
	// recursion descends into at most half as many leaves.
	if t-lo < hi-t {
		right := b.walk(t, hi)
		if b.full {
			return right
		}
		return b.join(b.walk(lo, t), right)
	}
	left := b.walk(lo, t)
	if b.full {
		return left
	}
	return b.join(left, b.walk(t, hi))
}

func newMergeSource(a []int64, m, n int, byRows bool) (mergeSource, error) {
	if m < 1 || n < 1 || len(a)%n != 0 || len(a)/n != m || max(m, n) > linearMax {
		return mergeSource{}, ErrShape
	}
	s := mergeSource{data: a, leaves: n, outputs: m, step: 1, stride: n}
	if byRows {
		s.leaves, s.outputs, s.step, s.stride = m, n, n, 1
	}
	return s, nil
}

// CompileMerge builds an exact evaluation stream for a row-major
// m by n matrix. It reads the coefficients only during compilation.
// Fixed tree shapes require deterministic O(m*n) time. Interval
// optimization requires O(m*n+d³) time for d leaves. MergeGuarded
// takes O(m*n+(d+s)log(d+1)) time for s nonzeros.
func CompileMerge(a []int64, m, n int, opt MergeOptions) (*MergeTree, error) {
	s, err := newMergeSource(a, m, n, opt.ByRows)
	if err != nil || opt.Mode > MergeWaves || opt.Gates < 0 || opt.Gates > linearMax {
		return nil, ErrShape
	}
	if opt.Gates == 0 {
		opt.Gates = 1 << 20
	}
	if opt.Mode >= MergeGuarded {
		limit, err := guardLimit(m, n, opt)
		if err != nil {
			return nil, err
		}
		entries, err := s.nonzeros(limit)
		if err != nil {
			return nil, err
		}
		return compileEntries(entries, s.leaves, s.outputs, opt)
	}
	b := mergeBuild{mergeSource: s, linearBuilder: linearBuilder{inputs: s.leaves, limit: opt.Gates},
		zip: newMergeZip(s.outputs), buf: make([]wire, s.outputs+1)}
	if opt.Mode == MergeIntervals {
		limit, err := mergeBudget(s.leaves, opt)
		if err != nil {
			return nil, err
		}
		b.split, _, err = s.bestIntervals(limit)
		if err != nil {
			return nil, err
		}
	}
	var root mergeBlock
	var lower int
	var certified bool
	if opt.Mode == MergeGreedy {
		limit := opt.Checks
		if limit == 0 {
			limit = 1 << 26
		}
		if uint64(len(a)) > min(limit, uint64(linearMax)) {
			return nil, ErrMergeLimit
		}
		root, lower = b.greedy()
		certified = true
		for _, v := range a {
			if v == 0 {
				certified = false
				break
			}
		}
	} else if opt.Mode == MergePrefix {
		root = b.leaf(0)
		for i := 1; i < s.leaves && !b.full; i++ {
			root = b.join(root, b.leaf(i))
		}
	} else {
		root = b.walk(0, s.leaves)
	}
	if b.full {
		return nil, ErrMergeLimit
	}
	out := make([]wire, s.outputs)
	for i, j := range root.id {
		out[i] = root.values[j]
	}
	p, ok := b.finish(out)
	if !ok {
		return nil, ErrMergeLimit
	}
	return &MergeTree{program: p, reverse: opt.ByRows, lower: lower, certified: certified}, nil
}
