package rowtrie

import "math/bits"

// maxima answers suffix-divergence queries on an unchanging slice.
// A block is one machine word in length. The increasing set bits at i
// identify a decreasing stack of possible maxima ending at i. Complete
// blocks use two overlapping powers of two. There are O(n/w * log n)
// entries for those blocks, where w >= log2 n for an addressable slice.
type maxima struct {
	data, suffix, table []int
	mask                []uint
	blocks              int
}

func (r *maxima) build(xs []int) {
	const w = bits.UintSize
	nb := 1 + (len(xs)-1)/w
	if len(r.mask) != len(xs) {
		r.mask = make([]uint, len(xs))
		r.suffix = make([]int, len(xs))
		r.table = make([]int, nb*bits.Len(uint(nb)))
		r.blocks = nb
	}
	r.data = xs
	for b := range nb {
		start := b * w
		end := min(start+w, len(xs))
		var stack uint
		for i := start; i < end; i++ {
			for stack != 0 {
				last := bits.Len(stack) - 1
				if xs[start+last] > xs[i] {
					break
				}
				stack ^= 1 << last
			}
			stack |= 1 << (i - start)
			r.mask[i] = stack
		}
		f := xs[end-1]
		for i := end - 1; i >= start; i-- {
			f = max(f, xs[i])
			r.suffix[i] = f
		}
		r.table[b] = f
	}
	for level, half := 1, 1; 2*half <= nb; level, half = level+1, 2*half {
		p := (level - 1) * nb
		for i := 0; i+2*half <= nb; i++ {
			r.table[p+nb+i] = max(r.table[p+i], r.table[p+i+half])
		}
	}
}

// Query inclusive endpoints. Callers request only nonempty ranges.
func (r *maxima) get(lo, hi int) int {
	if lo == hi {
		return r.data[hi]
	}
	const w = bits.UintSize
	left, right := lo/w, hi/w
	if left == right {
		return r.data[right*w+bits.TrailingZeros(r.mask[hi]&(^uint(0)<<(lo%w)))]
	}
	v := max(r.suffix[lo], r.data[right*w+bits.TrailingZeros(r.mask[hi])])
	if inner := right - left - 1; inner > 0 {
		j := bits.Len(uint(inner)) - 1
		base := j * r.blocks
		v = max(v, r.table[base+left+1], r.table[base+right-(1<<j)])
	}
	return v
}
