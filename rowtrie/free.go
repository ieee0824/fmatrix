package rowtrie

import (
	"encoding/binary"
	"errors"
	"math"
	"math/bits"
	"slices"
	"unsafe"
)

// ErrBudget means the number of subsets of distinct nonzero column
// partitions exceeds the caller's budget. Optimize always uses linear space.
var ErrBudget = errors.New("rowtrie: subset budget exceeded")

type columnType struct {
	columns []int
	labels  []uint32
	size    int
}

type grouped struct {
	types                   []columnType
	zero                    []int
	support                 []int
	nonzero, active, scaled uint64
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
func (c *census) count(z grouped, set int) (patterns, active int) {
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
		if c.seen[x] == set {
			continue
		}
		c.seen[x] = set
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
		ids: a.ids + b.ids, blocks: a.blocks + b.blocks}
}

func closeBlock(p path, active, patterns, m int, opt Options) path {
	p.adds += uint64(active)
	p.ids = uint64(m) * uint64(idBytes(patterns))
	p.blocks = 1
	p.score += uint64(active) + uint64(opt.PerBlock) + p.ids*uint64(opt.PerIndexByte)
	return p
}

// OptimizeFree minimizes the same score as Optimize over every permutation
// of the columns and every cut. Equal zero-preserving row partitions can
// be made contiguous. With d nonempty types the caller must allow 2^d
// subsets; time is O(m*k + m*d*2^d + 3^d) in expectation. The workspace
// is O(m*d + k + 2^d). Use Optimize for many unrelated columns.
func OptimizeFree[T Integer](a []T, rows, cols int, opt Options, budget int) (Layout, error) {
	z, err := group(a, rows, cols, opt, budget)
	if err != nil {
		return Layout{}, err
	}
	d := len(z.types)
	if d == 0 {
		return Optimize(a, rows, cols, opt)
	}
	n := 1 << d
	if n > math.MaxInt/int(unsafe.Sizeof(subset{})) {
		return Layout{}, ErrBudget
	}
	dp := make([]subset, n)
	s := census{ranks: make([]uint32, rows), seen: make([]int, rows+1),
		extension: make([]int, d), alone: make([]int, d), pairs: make(map[uint64]uint32)}
	for set := 1; set < n; set++ {
		v := &dp[set]
		v.patterns, v.active = s.count(z, set)
		if opt.MaxPatterns == 0 || v.patterns <= opt.MaxPatterns {
			// Select the last type. Repeating it does not change the
			// completed partition. Only the first copy can start from zero.
			have := false
			for rest := set; rest != 0; rest &= rest - 1 {
				i := bits.TrailingZeros(uint(rest))
				p := dp[set^(1<<i)].prefix
				steps := uint64(len(z.types[i].columns)) * uint64(s.extension[i])
				added := steps - uint64(s.alone[i])
				p.adds += added
				p.steps += steps
				p.score += added + steps*uint64(opt.PerStep)
				if !have || p.before(v.prefix) {
					v.prefix = p
					v.last = i
					have = true
				}
			}
			v.part = set
			v.best = closeBlock(v.prefix, v.active, v.patterns, rows, opt)
		}
		// Require the first block to include the lowest type. Skip
		// any block already strictly dominated by one of its partitions.
		tail := set & (set - 1)
		for rest := tail; rest != 0; rest = (rest - 1) & tail {
			part := set ^ rest
			if dp[part].part != part {
				continue
			}
			p := combine(dp[part].best, dp[rest].best)
			if v.part == 0 || p.before(v.best) {
				v.part = part
				v.best = p
			}
		}
		if v.part == 0 {
			return Layout{}, ErrLimit
		}
	}
	p := dp[n-1].best
	out := Layout{Score: p.score - z.active, Additions: p.adds - z.active,
		Multiplies: z.scaled, DirectAdditions: z.nonzero - z.active,
		Steps: p.steps, IndexBytes: p.ids, Order: make([]int, 0, cols)}
	for set := n - 1; set != 0; {
		part := dp[set].part
		first := len(out.Order)
		var types []int
		for rest := part; rest != 0; {
			i := dp[rest].last
			types = append(types, i)
			rest ^= 1 << i
		}
		slices.Reverse(types)
		for _, i := range types {
			out.Order = append(out.Order, z.types[i].columns...)
		}
		if first == 0 {
			out.Order = append(out.Order, z.zero...)
		}
		block := Block{First: first, End: len(out.Order), Patterns: dp[part].patterns, Active: dp[part].active}
		out.PeakPatterns = max(out.PeakPatterns, block.Patterns)
		out.Blocks = append(out.Blocks, block)
		set ^= part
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
