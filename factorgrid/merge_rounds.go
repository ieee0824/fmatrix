package factorgrid

import "math/bits"

// Watch at most two ranges for each boundary, one on each side.
// A local range has its owner in the same block. A nonlocal watch
// has four reserved link slots, so the slot number encodes its owner.
// Head -1 marks a set whose first notification has already propagated.
type peelSignals struct {
	peelIndex
	heads, link    []int32
	watchers, live [2][]uint
	pending        []uint8
	queue          []int
}

func (u peelIndex) signals(left, right []int) *peelSignals {
	p := &peelSignals{peelIndex: u, heads: make([]int32, u.nodes), pending: make([]uint8, u.n), queue: make([]int, 0, u.n-1)}
	for side := range 2 {
		marks, live := make([]uint, u.n), make([]uint, u.blocks)
		p.watchers[side], p.live[side] = marks, live
		for k := 1; k < u.n; k++ {
			lo, hi := left[k], k
			if side == 1 {
				lo, hi = k, u.n-right[u.n-k]
			}
			if lo == 0 || hi == u.n {
				continue
			}
			p.pending[k] |= 1 << side
			if lo/u.width == hi/u.width {
				bit := uint(1) << (k % u.width)
				marks[lo] ^= bit
				if (hi+1)/u.width == lo/u.width && hi+1 < u.n {
					marks[hi+1] ^= bit
				}
				live[k/u.width] |= bit
			} else {
				if p.link == nil {
					p.link = make([]int32, 8*(u.n-1))
				}
				slot := 8*(k-1) + 4*side
				u.cover(lo, hi, func(node int) {
					p.link[slot] = p.heads[node]
					p.heads[node] = int32(slot + 1)
					slot++
				})
			}
		}
		for i := 1; i < u.n; i++ {
			if i%u.width != 0 {
				marks[i] ^= marks[i-1]
			}
		}
	}
	for k := 1; k < u.n; k++ {
		if p.pending[k] == 0 {
			p.queue = append(p.queue, k)
		}
	}
	return p
}

func (p *peelSignals) notify(k, side int) {
	before := p.pending[k]
	p.pending[k] &^= 1 << side
	if before != 0 && p.pending[k] == 0 {
		p.queue = append(p.queue, k)
	}
}

func (p *peelSignals) fire(node int) bool {
	first := p.heads[node]
	if first < 0 {
		return false
	}
	p.heads[node] = -1
	for j := int(first) - 1; j >= 0; j = int(p.link[j]) - 1 {
		p.notify(1+j/8, j/4%2)
	}
	return true
}

// The two parents of a length-2^j set have it as their first or
// their last half, provided that the parent lies within the array.
func (p *peelSignals) climb(j, start int) {
	if !p.fire(p.macro(j, start)) {
		return
	}
	span := 1 << j
	if start+2*span <= p.blocks {
		p.climb(j+1, start)
	}
	if start >= span {
		p.climb(j+1, start-span)
	}
}

func (p *peelSignals) cut(k int) {
	b := k / p.width
	for side := range 2 {
		ready := p.watchers[side][k] & p.live[side][b]
		p.live[side][b] &^= ready
		for ready != 0 {
			p.notify(b*p.width+bits.TrailingZeros(ready), side)
			ready &= ready - 1
		}
	}
	for i := k; i < min(p.n, (b+1)*p.width); i++ {
		if !p.fire(i) {
			break
		}
	}
	for i := k; i >= b*p.width; i-- {
		if !p.fire(p.n + i) {
			break
		}
	}
	p.climb(0, b)
}

// Round numbers are one-based. A zero denotes an irreducible
// boundary. The returned queue is a legal binary serialization,
// with possibly different orderings inside the same round.
func (u peelIndex) rounds(g []pairGuard) ([]int, []int) {
	p := u.signals(u.limits(g, false), u.limits(g, true))
	round := make([]int, u.n)
	for first, stage := 0, 1; first < len(p.queue); stage++ {
		end := len(p.queue)
		for _, k := range p.queue[first:end] {
			round[k] = stage
			p.cut(k)
		}
		first = end
	}
	return round, p.queue
}
