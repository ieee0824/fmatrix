package rowtrie

import (
	"encoding/binary"
	"errors"
	"math"
	"math/bits"
	"slices"
	"unsafe"
)

// ErrBudget means the table of column-type states exceeds the budget.
var ErrBudget = errors.New("rowtrie: state budget exceeded")

type columnType struct {
	columns []int
	labels  []uint32
	size    int
}

type grouped struct {
	types                          []columnType
	zero                           []int
	support                        []int
	nonzero, active, scaled, terms uint64
}

// Canonical labels in first-appearance order; only zero has label 0.
// Equal signatures mean equal partitions of the rows plus a zero sentinel.
// Go compares full keys, including when hash values collide.
func group[T Integer](a []T, m, k int, opt Options, budget int) (grouped, error) {
	var z grouped
	if err := valid(len(a), m, k, opt); err != nil {
		return z, err
	}
	if budget < 1 {
		return z, ErrBudget
	}
	if m > math.MaxInt/4 {
		return z, ErrShape
	}
	z.support = make([]int, m)
	buf := make([]byte, 4*m)
	ids := make(map[T]uint32)
	lookup := make(map[string]int)
	subsets := 1
	for j := range k {
		clear(ids)
		for i := range m {
			x := a[i*k+j]
			var c uint32
			if x != 0 {
				z.nonzero++
				c = ids[x]
				if c == 0 {
					c = uint32(len(ids) + 1)
					ids[x] = c
					if x != 1 {
						z.scaled++
					}
				}
			}
			binary.LittleEndian.PutUint32(buf[4*i:], c)
		}
		z.terms += uint64(len(ids))
		if len(ids) == 0 {
			z.zero = append(z.zero, j)
			continue
		}
		if opt.MaxPatterns > 0 && len(ids) > opt.MaxPatterns {
			return grouped{}, ErrLimit
		}
		idx, found := lookup[string(buf)]
		if !found {
			if subsets > budget/2 {
				return grouped{}, ErrBudget
			}
			idx = len(z.types)
			lookup[string(buf)] = idx
			labels := make([]uint32, m)
			for i := range m {
				labels[i] = binary.LittleEndian.Uint32(buf[4*i:])
				if labels[i] != 0 {
					if z.support[i] == 0 {
						z.active++
					}
					z.support[i] |= subsets
				}
			}
			z.types = append(z.types, columnType{labels: labels, size: len(ids)})
			subsets *= 2
		}
		z.types[idx].columns = append(z.types[idx].columns, j)
	}
	return z, nil
}

type subset struct {
	prefix, best     path // one open block, then the best closed partition
	last, part       int
	patterns, active int
}

type census struct {
	ranks                  []uint32
	seen, extension, alone []int
	pairs                  map[uint64]uint32
}

// Count nonzero extensions for every possible final type of this subset.
// One representative per distinct projected row suffices. No row tuples
// or large-integer fingerprints are needed.
func (c *census) count(z grouped, set, stamp int) (patterns, active int) {
	first := bits.TrailingZeros(uint(set))
	copy(c.ranks, z.types[first].labels)
	for rest := set & (set - 1); rest != 0; rest &= rest - 1 {
		more := z.types[bits.TrailingZeros(uint(rest))].labels
		clear(c.pairs)
		for i, r := range c.ranks {
			key := uint64(r)<<32 | uint64(more[i])
			if key == 0 {
				continue
			}
			rank := c.pairs[key]
			if rank == 0 {
				rank = uint32(len(c.pairs) + 1)
				c.pairs[key] = rank
			}
			c.ranks[i] = rank
		}
	}
	clear(c.extension)
	clear(c.alone)
	for i, x := range c.ranks {
		if x == 0 {
			continue
		}
		active++
		if c.seen[x] == stamp {
			continue
		}
		c.seen[x] = stamp
		patterns++
		mask := z.support[i] & set
		if mask&(mask-1) == 0 {
			c.alone[bits.TrailingZeros(uint(mask))]++
		}
		for ; mask != 0; mask &= mask - 1 {
			c.extension[bits.TrailingZeros(uint(mask))]++
		}
	}
	return patterns, active
}

func combine(a, b path) path {
	return path{score: a.score + b.score, adds: a.adds + b.adds, steps: a.steps + b.steps,
		ids: a.ids + b.ids, blocks: a.blocks + b.blocks, payload: a.payload + b.payload}
}

// A state has one digit per type, counting how much has been used.
// Without history the only choices are 0 and w. With a mask charge,
// a proper prefix of a solution may also use just the first column.
// The remaining w-1 is a legal single block, but is not a prefix state
// if w>2. Encode these as 0,1,2,3, so that subtraction gives the amount
// placed in the final block without any borrow.
type digit struct{ unit, full, weight int }

func (d digit) at(i int) int { return (i / d.unit) % (d.full + 1) }
func (d digit) count(i int) int {
	x := d.at(i)
	switch {
	case x == 0:
		return 0
	case x == d.full:
		return d.weight
	case x == 1:
		return 1
	default:
		return d.weight - 1
	}
}

func positions(z grouped, opt Options, budget int) ([]digit, int, bool, error) {
	history := false
	if opt.PerPayloadByte != 0 {
		full := 1<<len(z.types) - 1
		for _, x := range z.support {
			if x != 0 && x != full {
				history = true
				break
			}
		}
	}
	// Moving everything to the cheapest occurrence saves at least
	// one addition and one edge if the earliest occurrence costs more.
	// Reorder blocks to introduce at most one additional bitmap.
	// Order can still matter when splitting is unnecessary.
	price := uint64(opt.PerPayloadByte)
	split := history && price*uint64(1+(len(z.support)-1)/8) > 1+uint64(opt.PerStep)+price*edgeSize
	dims := make([]digit, len(z.types))
	n := 1
	for j, x := range z.types {
		w := len(x.columns)
		f := 1
		if split {
			f = min(3, w)
		}
		if n > budget/(f+1) {
			return nil, 0, false, ErrBudget
		}
		dims[j] = digit{unit: n, full: f, weight: w}
		n *= f + 1
	}
	return dims, n, history, nil
}

// Visit all proper predecessors digitwise. The state s is a valid
// prefix, so each digit allows 0, then 1 (if present), then full.
func pred(s, p int, dims []digit) int {
	for _, d := range dims {
		x := d.at(p)
		if x == 0 {
			continue
		}
		p -= x * d.unit
		if x > 1 {
			p += d.unit
		}
		return p + s%d.unit
	}
	return 0
}

// OptimizeFree minimizes the same score as Optimize over every permutation
// of the columns and every cut. With d distinct nonzero types and a common
// support or no payload price, budget must allow 2^d states. Otherwise at most
// one factor per type is needed, bounded by min(multiplicity+1,4).
// The input can have many more columns than types. Optimize has linear
// expected time and space bounded by O(rows+cols), regardless of diversity.
func OptimizeFree[T Integer](a []T, rows, cols int, opt Options, budget int) (Layout, error) {
	z, err := group(a, rows, cols, opt, budget)
	if err != nil {
		return Layout{}, err
	}
	d := len(z.types)
	if d == 0 {
		return Optimize(a, rows, cols, opt)
	}
	dims, n, history, err := positions(z, opt, budget)
	if err != nil || n > math.MaxInt/int(unsafe.Sizeof(subset{})) {
		return Layout{}, ErrBudget
	}
	dp := make([]subset, n)
	s := census{ranks: make([]uint32, rows), seen: make([]int, rows+1), extension: make([]int, d), alone: make([]int, d), pairs: make(map[uint64]uint32)}
	for state := 1; state < n; state++ {
		v := &dp[state]
		set, canEnd := 0, true
		for i, x := range dims {
			digit := x.at(state)
			if digit > 0 {
				set |= 1 << i
			}
			if digit == 2 && x.full == 3 {
				canEnd = false
			}
		}
		v.patterns, v.active = s.count(z, set, state)
		if opt.MaxPatterns == 0 || v.patterns <= opt.MaxPatterns {
			have := false
			for mask := set; mask != 0; mask &= mask - 1 {
				i := bits.TrailingZeros(uint(mask))
				x := dims[i]
				p := dp[state-x.at(state)*x.unit].prefix
				steps := uint64(x.count(state)) * uint64(s.extension[i])
				p.extend(steps-uint64(s.alone[i]), steps, opt)
				if !have || p.before(v.prefix) {
					v.prefix = p
					v.last = i
					have = true
				}
			}
			v.part = state
			v.best = v.prefix
			v.best.close(rows, v.patterns, v.active, v.active, opt)
		}
		if !canEnd {
			continue
		}
		// Select the last block. Its first-use charge depends only on the
		// active-row counts before and after it. No history of the interior
		// ordering is needed. Without a mask charge, put the lowest type in
		// this block by symmetry and ignore blocks dominated by partitions.
		tail := state & (state - 1)
		prev := tail
		if history {
			prev = pred(state, state, dims)
		}
		for prev != 0 {
			part := state - prev
			u := &dp[part]
			if (!history && u.part == part) || (history && (opt.MaxPatterns == 0 || u.patterns <= opt.MaxPatterns)) {
				p := combine(dp[prev].best, u.prefix)
				p.close(rows, u.patterns, u.active, v.active-dp[prev].active, opt)
				if v.part == 0 || p.before(v.best) {
					v.best = p
					v.part = part
				}
			}
			if history {
				prev = pred(state, prev, dims)
			} else {
				prev = (prev - 1) & tail
			}
		}
		if v.part == 0 {
			return Layout{}, ErrLimit
		}
	}
	out := dp[n-1].best.layout(z.terms, z.nonzero, z.active, z.scaled, opt)
	out.Order = make([]int, 0, cols)
	var parts []int
	for state := n - 1; state != 0; state -= dp[state].part {
		parts = append(parts, dp[state].part)
	}
	slices.Reverse(parts)
	used := make([]int, d)
	for _, part := range parts {
		first := len(out.Order)
		var types []int
		for rest := part; rest != 0; {
			i := dp[rest].last
			types = append(types, i)
			rest -= dims[i].at(rest) * dims[i].unit
		}
		slices.Reverse(types)
		for _, i := range types {
			h := used[i] + dims[i].count(part)
			out.Order = append(out.Order, z.types[i].columns[used[i]:h]...)
			used[i] = h
		}
		if first == 0 {
			out.Order = append(out.Order, z.zero...)
		}
		b := Block{First: first, End: len(out.Order), Patterns: dp[part].patterns, Active: dp[part].active}
		out.PeakPatterns = max(out.PeakPatterns, b.Patterns)
		out.Blocks = append(out.Blocks, b)
	}
	return out, nil
}

// CompileFree stores the original right row in each term, so Mul still
// accepts an ordinary right-hand matrix in its original row order.
func CompileFree[T Integer](a []T, rows, cols int, opt Options, budget int) (*Matrix, Layout, error) {
	l, err := OptimizeFree(a, rows, cols, opt, budget)
	if err != nil {
		return nil, Layout{}, err
	}
	return compileLayout(a, rows, cols, l)
}
