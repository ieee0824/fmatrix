//go:build !armprobe || routeprobe

package indexpanel

import (
	"math/bits"
	"slices"
)

// See tools/exploration/rivals/seventeenth/codec/ROUND2.md. Work from
// the last difference of a copy. Every copy longer than four contains
// a legal five-row copy, so detecting five is enough to request fallback.
const forwardLimit = 4

type forwardBucket struct {
	head, next []uint16 // row + 1, with zero for the end of a chain
	run        int      // consecutive ends having a legal shortest copy
}

// Linear over XOR, of full rank on the low 16 input bits. Differences
// of either sign share a bucket. This is only a filter, not equality.
func forwardKey(x shiftMask) uint16 {
	v := x[0] ^ bits.RotateLeft64(x[1], 13)
	w := uint32(v) ^ bits.RotateLeft32(uint32(v>>32), 11)
	return uint16(w) ^ uint16(w>>16)
}

// The two bits indicate equal and opposite physical differences,
// respectively. Zero differences admit both, even on extension.
func forwardSigns(x []shiftMask, t, q, h int) byte {
	a, b, c, d := x[t], x[t+h], x[q], x[q+h]
	lo, hi := a[0]^b[0], a[1]^b[1]
	if lo != c[0]^d[0] || hi != c[1]^d[1] {
		return 0
	}
	u, v := (a[0]^c[0])&lo, (a[1]^c[1])&hi
	if u|v == 0 {
		if lo|hi == 0 {
			return 3
		}
		return 1
	}
	if u == lo && v == hi {
		return 2
	}
	return 0
}

type forwardPrefix struct {
	price shiftPrice
	last  uint16 // last winning reference in this prefix, one-based
}

type forwardRef struct {
	start, prev uint16
	match       shiftMatch
}

type forwardDP struct {
	x      []shiftMask
	ring   [forwardLimit + 1]forwardPrefix
	best   forwardPrefix
	winner shiftMatch // length zero means append a literal
}

func (v *forwardDP) offer(u, p, length int, flags byte) {
	i := u - length
	c, cost := shiftPriceOf(v.x, i, shiftMatch{uint16(p), uint16(length), flags}, true)
	prefix := v.ring[i%len(v.ring)]
	if price := prefix.price.plus(cost); price.less(v.best.price) {
		v.best, v.winner = forwardPrefix{price, prefix.last}, c
	}
}

// q is the lower physical index of the parent pair corresponding to
// child indices t and t+h. For the shortest copy a positive reference
// dominates the negative one, by reversing the parent if necessary.
// Longer copies need both directions and the intersection of signs.
func (v *forwardDP) visit(u, t, q, h, limit int, signs byte, stats *FenceSearch) bool {
	flags := byte(h-1) * shiftTwo
	if signs&1 != 0 {
		v.offer(u, q, h+1, flags)
	} else {
		v.offer(u, q+h, h+1, flags|shiftReverse)
	}
	if limit == h+1 {
		return true
	}
	for dir := 0; dir < 2; dir++ {
		// Forward starts at q+h+1-length and ends at q+h.
		// Reverse starts at q+length-1 and must start before u-length.
		end := min(limit, q+h+1, t-q)
		if dir != 0 {
			end = min(limit, (u-q)/2)
		}
		left, possible := q, signs
		for length := h + 2; length <= end; length++ {
			left += 2*dir - 1
			stats.Extensions++
			possible &= forwardSigns(v.x, u-length, left, h)
			if possible == 0 {
				break
			}
			if length > forwardLimit {
				return false
			}
			f := flags | byte(dir)*shiftReverse
			if possible&(1<<dir) == 0 {
				f |= shiftSubtract
			}
			v.offer(u, left+dir*h, length, f)
		}
	}
	return true
}

// Only strict improvements over literal continuation need a node.
// The winning path may bypass previously winning references.
func forwardEncode(x []shiftMask, k int, refs []forwardRef, end forwardPrefix) *TranslatePlan {
	if end.last == 0 {
		c := shiftMatch{from: uint16(len(x) - 1), length: 1}
		return shiftEncodeOrdered(x, k, []shiftMatch{c}, end.price.size, true)
	}
	path := make([]shiftMatch, 0, min(len(x), 2*len(refs)+1))
	stop := len(x)
	for id := end.last; id != 0; {
		r := refs[id-1]
		if gap := stop - int(r.start) - int(r.match.length); gap > 0 {
			path = append(path, shiftMatch{from: uint16(gap - 1), length: 1})
		}
		path = append(path, r.match)
		stop, id = int(r.start), r.prev
	}
	if stop != 0 {
		path = append(path, shiftMatch{from: uint16(stop - 1), length: 1})
	}
	slices.Reverse(path)
	return shiftEncodeOrdered(x, k, path, end.price.size, true)
}

// Parents counts physical bucket visits, including the first visit
// over budget. Hits counts exact signed matches among those checked.
// Each checked visit needs at most 6 extra difference comparisons for
// h=1 (lengths 3,4,5 in two directions), or 4 for h=2. Tests counts
// visits plus these Extensions. Thus Tests <= 7*budget, plus one only
// on budget exhaustion. With budget=3*m this is at most 21*m+1.
func forwardPlan(x []shiftMask, k, budget int) (*TranslatePlan, FenceSearch) {
	var stats FenceSearch
	m := len(x)
	if budget <= 0 || m == 0 || m > 65535 || k < 1 || k > 128 {
		return nil, stats
	}
	// Leave room for both counters and the over-budget visit on 32-bit ARM.
	budget = min(budget, (int(^uint(0)>>1)-1)/7)
	b := 1 << bits.Len(uint(m-1))
	buf := make([]uint16, 2*(b+m))
	var groups [2]forwardBucket
	for i := range groups {
		groups[i].head, groups[i].next = buf[:b], buf[b:b+m]
		buf = buf[b+m:]
	}
	var keys [8]uint16
	var refs []forwardRef
	dp := forwardDP{x: x}
	for i, row := range x {
		u := i + 1
		keys[i&7] = forwardKey(row)
		dp.best = dp.ring[i%len(dp.ring)]
		dp.best.price = dp.best.price.plus(shiftLiteralPrice(row))
		dp.winner = shiftMatch{}
		for h := 1; h <= 2; h++ {
			t := i - h
			j := t - h - 1
			if j < 0 {
				continue
			}
			// Delay insertion until j+h<t. No old parent ever expires.
			// The oldest key still needed is i-5, for period two.
			g := &groups[h-1]
			z := int(keys[j&7]^keys[(j+h)&7]) & (b - 1)
			g.next[j], g.head[z] = g.head[z], uint16(j+1)
			z = int(keys[t&7]^keys[i&7]) & (b - 1)
			// Every longer copy also has matching shorter subcopies
			// ending at each of the immediately preceding positions.
			limit := min(forwardLimit+1, h+1+g.run)
			hit := false
			for id := g.head[z]; id != 0; id = g.next[id-1] {
				stats.Parents++
				if stats.Parents > budget {
					stats.Tests = stats.Parents + stats.Extensions
					return nil, stats
				}
				q := int(id) - 1
				signs := forwardSigns(x, t, q, h)
				if signs == 0 {
					continue
				}
				hit = true
				stats.Hits++
				if !dp.visit(u, t, q, h, limit, signs, &stats) {
					stats.Tests = stats.Parents + stats.Extensions
					return nil, stats
				}
			}
			if hit {
				g.run++
			} else {
				g.run = 0
			}
		}
		if dp.winner.length != 0 {
			start := u - int(dp.winner.length)
			refs = append(refs, forwardRef{uint16(start), dp.best.last, dp.winner})
			dp.best.last = uint16(len(refs))
		}
		dp.ring[u%len(dp.ring)] = dp.best
	}
	stats.Tests = stats.Parents + stats.Extensions
	c := dp.best.price
	stats.ParentSearch = ParentSearch{Bytes: c.size, Adds: c.adds, Lower: c.size, LowerAdds: c.adds}
	stats.Path = "forward"
	return forwardEncode(x, k, refs, dp.best), stats
}
