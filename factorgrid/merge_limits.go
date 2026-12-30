package factorgrid

import "math/bits"

// Prefixes and suffixes inside log-sized blocks, plus overlapping
// power-of-two ranges of whole blocks. A crossing range is covered
// by at most four sets. Overlap is harmless for maximum and OR.
type peelIndex struct{ n, width, blocks, levels, nodes int }

func newPeelIndex(n int) peelIndex {
	return peelLayout(n, bits.Len(uint(n)))
}

func peelLayout(n, w int) peelIndex {
	m := (n-1)/w + 1
	levels := bits.Len(uint(m))
	return peelIndex{n, w, m, levels, 2*n + m*levels}
}

func (u peelIndex) macro(level, start int) int {
	return 2*u.n + level*u.blocks + start
}

// Each prefix node is named by its last position, each suffix
// node by n plus its first position. The caller handles local sets.
func (u peelIndex) cover(lo, hi int, visit func(int)) {
	visit(u.n + lo)
	visit(hi)
	l, r := lo/u.width+1, hi/u.width
	if l >= r {
		return
	}
	level := bits.Len(uint(r-l)) - 1
	visit(u.macro(level, l))
	last := r - (1 << level)
	if last != l {
		visit(u.macro(level, last))
	}
}

// Propagate maxima to individual positions. Only the prefix OR
// suffix that actually covers a position should contribute there.
func (u peelIndex) spread(tags, out []int) {
	for j := u.levels - 1; j > 0; j-- {
		half := 1 << (j - 1)
		for i := 0; i+2*half <= u.blocks; i++ {
			x := tags[u.macro(j, i)]
			k := u.macro(j-1, i)
			tags[k] = max(tags[k], x)
			tags[k+half] = max(tags[k+half], x)
		}
	}
	for j := 0; j < u.blocks; j++ {
		first, last := j*u.width, min((j+1)*u.width, u.n)
		a, b := tags[u.macro(0, j)], 0
		for i := first; i < last; i++ {
			z := first + last - 1 - i
			a = max(a, tags[z])
			b = max(b, tags[u.n+i])
			out[z] = max(out[z], a)
			out[i] = max(out[i], b)
		}
	}
}

// Keep only the nearest release threshold per boundary and side.
// The right side is reflected: cut k is at n-k in reflected order.
// This reduction is valid only before the first positive-excess cut.
func (u peelIndex) limits(g []pairGuard, reverse bool) []int {
	out := make([]int, u.n)
	if len(g) == 0 {
		return out
	}
	tags := make([]int, u.nodes)
	heads, next := make([]int, u.n), make([]int, len(g))
	reflect := func(x pairGuard) (int, int, int) {
		if reverse {
			return u.n - x.hi, u.n - x.lo, u.n - x.last
		}
		return x.lo, x.hi, x.first
	}
	for i, x := range g {
		lo, hi, t := reflect(x)
		if t >= lo {
			continue
		} // this guard faces the other direction
		if lo/u.width != hi/u.width {
			u.cover(lo, hi, func(node int) { tags[node] = max(tags[node], t) })
			continue
		}
		next[i] = heads[t]
		heads[t] = i + 1
	}
	// Local rules in decreasing order only need to visit positions
	// which have not yet received a local maximum. At most n visits.
	done := make([]uint, u.blocks)
	for t := u.n - 1; t > 0; t-- {
		for id := heads[t]; id > 0; id = next[id-1] {
			lo, hi, _ := reflect(g[id-1])
			b := lo / u.width
			top := uint(1) << (hi%u.width + 1)
			bot := uint(1) << (lo % u.width)
			mask := (top - bot) &^ done[b]
			done[b] |= mask
			for mask != 0 {
				p := bits.TrailingZeros(mask)
				out[b*u.width+p] = t
				mask &= mask - 1
			}
		}
	}
	u.spread(tags, out)
	return out
}
