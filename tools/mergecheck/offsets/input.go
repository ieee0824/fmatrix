package main

import (
	"errors"
	"math/bits"
	"slices"
)

type cost struct {
	reads, placements, terms         uint64
	keys, moves, passes, comparisons uint64
	updates, probes, ring            uint64
}

func (x *cost) add(y cost) {
	x.reads += y.reads
	x.placements += y.placements
	x.terms += y.terms
	x.keys += y.keys
	x.moves += y.moves
	x.passes += y.passes
	x.comparisons += y.comparisons
	x.updates += y.updates
	x.probes += y.probes
	x.ring += y.ring
}

type entry struct {
	i, j int
	z    int64
}

type term struct {
	j int
	z int64
}

type problem struct {
	rows, cols  [][]term
	left, right []uint64
	l, r, total uint64
	nnz         int
	prep        cost
}

const sizeLimit = 1 << 20

var errInput = errors.New("offsets: invalid shape, weights or sparse entries")

func weightSum(w []uint64) (uint64, bool) {
	if len(w) == 0 || len(w) > sizeLimit {
		return 0, false
	}
	var s uint64
	for _, v := range w {
		if v == 0 || v > ^uint64(0)-s {
			return 0, false
		}
		s += v
	}
	return s, true
}

func newProblem(left, right []uint64) (*problem, error) {
	l, ok := weightSum(left)
	r, valid := weightSum(right)
	// Even the sum of two scaled marginal errors fits in uint64.
	if !ok || !valid || l > (^uint64(0)/2)/r {
		return nil, errInput
	}
	return &problem{
		rows: make([][]term, len(left)), cols: make([][]term, len(right)),
		left: slices.Clone(left), right: slices.Clone(right),
		l: l, r: r, total: l * r,
	}, nil
}

func (p *problem) insert(i, j int, z int64) {
	p.rows[i] = append(p.rows[i], term{j, z})
	p.cols[j] = append(p.cols[j], term{i, z})
	p.nnz++
	p.prep.placements += 2
}

// denseProblem reads all entries, including zeros, exactly once.
func denseProblem(left, right []uint64, data []int64) (*problem, error) {
	p, err := newProblem(left, right)
	if err != nil || len(data) > sizeLimit || len(data)%len(right) != 0 || len(data)/len(right) != len(left) {
		return nil, errInput
	}
	for pos, z := range data {
		p.prep.reads++
		if z != 0 {
			p.insert(pos/len(right), pos%len(right), z)
		}
	}
	return p, nil
}

// sparseProblem accepts unordered nonzero triples; duplicates are
// errors even when the values would have cancelled modulo 2^64.
func sparseProblem(left, right []uint64, data []entry) (*problem, error) {
	p, err := newProblem(left, right)
	if err != nil || len(data) > sizeLimit {
		return nil, errInput
	}
	for _, e := range data {
		if e.i < 0 || e.i >= len(left) || e.j < 0 || e.j >= len(right) || e.z == 0 {
			return nil, errInput
		}
		p.prep.reads++
		p.insert(e.i, e.j, e.z)
	}
	seen := make([]int, len(right))
	for i, row := range p.rows {
		for _, e := range row {
			p.prep.terms++
			if seen[e.j] == i+1 {
				return nil, errInput
			}
			seen[e.j] = i + 1
		}
	}
	return p, nil
}

// Stable unsigned ordering. Constant bytes need no permutation.
// The small path has bounded length, so the whole sort is linear.
func order(keys []uint64, c *cost) []int {
	n := len(keys)
	c.keys += uint64(n)
	id := make([]int, n)
	var vary uint64
	for i, key := range keys {
		id[i] = i
		vary |= key ^ keys[0]
	}
	if vary == 0 {
		return id
	}
	if n <= 24 {
		for i := 1; i < n; i++ {
			j := i
			for j > 0 {
				c.comparisons++
				if keys[id[j-1]] <= keys[i] {
					break
				}
				id[j] = id[j-1]
				c.moves++
				j--
			}
			id[j] = i
			c.moves++
		}
		return id
	}
	scratch := make([]int, n)
	for vary != 0 {
		shift := uint(bits.TrailingZeros64(vary) &^ 7)
		vary &^= uint64(255) << shift
		c.passes++
		var pos [256]int
		for _, key := range keys {
			pos[byte(key>>shift)]++
		}
		k := 0
		for i, count := range pos {
			pos[i] = k
			k += count
		}
		for _, i := range id {
			b := byte(keys[i] >> shift)
			scratch[pos[b]] = i
			pos[b]++
		}
		c.moves += uint64(n)
		id, scratch = scratch, id
	}
	return id
}

// Integer label IDs in signed order. Ascending ID breaks mode ties.
func labels(values []int64, c *cost) ([]int, []int64) {
	keys := make([]uint64, len(values))
	for i, x := range values {
		keys[i] = uint64(x) ^ (uint64(1) << 63)
	}
	id := make([]int, len(values))
	var dictionary []int64
	for _, i := range order(keys, c) {
		x := values[i]
		if len(dictionary) == 0 || x != dictionary[len(dictionary)-1] {
			dictionary = append(dictionary, x)
		}
		id[i] = len(dictionary) - 1
	}
	return id, dictionary
}
