package factorgrid

import "math/bits"

// mergeMax gives constant-time range maximum queries on immutable
// integer keys, including negative values. A block fits in a word.
// Within a block, mask[i] retains the candidates for a suffix ending
// at i, in strictly decreasing order of value. Between full blocks,
// two (possibly overlapping) power-of-two ranges cover any query.
type mergeMax struct {
	values []int
	mask   []uint
	top    [][]int
	block  int
}

func newMergeMax(values []int) mergeMax {
	n := len(values)
	if n == 0 {
		return mergeMax{}
	}
	b := bits.Len(uint(n))
	q := mergeMax{values: values, mask: make([]uint, n), block: b}
	level := make([]int, (n-1)/b+1)
	for base := 0; base < n; base += b {
		var z uint
		for i := base; i < min(base+b, n); i++ {
			for z != 0 {
				j := bits.Len(z) - 1
				if values[base+j] > values[i] {
					break
				}
				z ^= uint(1) << j
			}
			z |= uint(1) << (i - base)
			q.mask[i] = z
		}
		level[base/b] = values[base+bits.TrailingZeros(z)]
	}
	q.top = append(q.top, level)
	// At most ceil(n/b)*b table entries. Each position was pushed
	// once, and can have been popped at most once.
	for step := 1; step < len(level); step *= 2 {
		parent := make([]int, len(level)-step)
		for j := range parent {
			parent[j] = max(level[j], level[j+step])
		}
		q.top = append(q.top, parent)
		level = parent
	}
	return q
}
func (q mergeMax) small(base, lo, last int) int {
	mask := q.mask[last] & (^uint(0) << (lo - base))
	return q.values[base+bits.TrailingZeros(mask)]
}
func (q mergeMax) get(lo, hi int) int {
	first, last := lo/q.block, (hi-1)/q.block
	if first == last {
		return q.small(first*q.block, lo, hi-1)
	}
	x := max(q.small(first*q.block, lo, (first+1)*q.block-1), q.small(last*q.block, last*q.block, hi-1))
	first++
	if first == last {
		return x
	}
	k := bits.Len(uint(last-first)) - 1
	return max(x, q.top[k][first], q.top[k][last-(1<<k)])
}
