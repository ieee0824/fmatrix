//go:build chainbench || armprobe

package blockdot

// CompactRoute4 keeps every row in its original position, even for a
// non-monotone tree. Signed offsets and the two child-direction flags
// fit in the existing segment descriptor. No explicit ordering array
// or stack is retained.
type CompactRoute4 struct {
	q      RowRoute4
	radius int
}

func (p *CompactRoute4) Bytes() int           { return p.q.Bytes() }
func (p *CompactRoute4) WorkLen4() int        { return p.q.WorkLen4() }
func (p *CompactRoute4) Records() int         { return p.q.Records() }
func (p *CompactRoute4) Groups() int          { return p.q.Groups() }
func (p *CompactRoute4) Stats() RowRouteStats { return p.q.Stats() }
func (p *CompactRoute4) Checksum() uint32     { return p.q.Checksum() }

// A far count of 15 is impossible after the rightmost scan. Use it
// to escape the only two overflows: raw==4096 or near==512. Each
// such segment is entirely occupied by the corresponding record type.
func (q routeSegment) compactTag() uint32 {
	t := uint32(q.near<<16 | q.far<<12 | q.raw)
	if q.raw == 4096 {
		t = 15 << 12
	}
	if q.near == 512 {
		t = 15<<12 | 1
	}
	if q.flip {
		t |= 1 << 25
	}
	return t
}

func expandRoute(t uint32) uint32 {
	sign := t & (1 << 25) << 2
	if t>>12&15 == 15 {
		if t&1 != 0 {
			return sign | 512<<17
		}
		return sign | 4096
	}
	return sign | (t&0x1fff000)<<1 | (t & 4095)
}

const (
	routeLower uint32 = 1 << 26
	routeUpper uint32 = 1 << 27
)

// PackCompactRoute4 optimizes the exact payload with fixed four-byte
// descriptors. Only actual data and descriptors survive preparation.
// Both orientations of every edge have exactly the same optimum size.
func PackCompactRoute4(a []int8, m, k, radius, objective int) (*CompactRoute4, error) {
	if !validShared(a, m, k) || m > 65535 || radius < 0 || radius > 7 ||
		(objective != RowRouteBytes && objective != RowRouteHamming) {
		return nil, ErrShape
	}
	radius = min(radius, m-1)
	slabs := (k + 8191) / 8192
	p := &CompactRoute4{q: RowRoute4{m: m, k: k, desc: make([]uint32, m*slabs)}, radius: radius}
	q := &p.q
	s := routeSearch{nodes: make([]routeVertex, m), heap: make([]uint16, m), byPairs: objective == RowRouteHamming}
	for h := range slabs {
		panel := routeSlab{a, k, h * 8192, min(k, (h+1)*8192)}
		desc := q.desc[h*m : (h+1)*m]
		_, _, tree := s.choose(desc, panel, radius, true)
		// Each extracted key records the parent already in the tree.
		// Replace the temporary ordering with signed parent distances.
		for i, v := range s.nodes {
			if v.key.parent == 0 {
				desc[i] = 0
			} else {
				j := int(v.key.parent) - 1
				desc[i] = uint32(j-i) << 28
			}
		}
		if tree.links > 0 && h > 0 {
			q.ring = m
		}
		for i, t := range desc {
			d := int(int32(t) >> 28)
			if d < 0 {
				desc[i+d] |= routeUpper
			}
			if d > 0 {
				desc[i+d] |= routeLower
			}
		}
		q.stats.Trees++
		q.stats.Candidates += m + radius*m - radius*(radius+1)/2
		q.stats.Pairs += tree.pairs
		q.stats.Links += tree.links
		q.stats.TreeWords += tree.words
		q.stats.TreePairs += tree.pairs
	}
	q.data = make([]uint32, q.stats.TreeWords)
	out := q.data
	for h := range slabs {
		panel := routeSlab{a, k, h * 8192, min(k, (h+1)*8192)}
		desc := q.desc[h*m : (h+1)*m]
		for i, t := range desc {
			row := panel.row(i)
			var prev []int8
			if d := int(int32(t) >> 28); d != 0 {
				prev = panel.row(i + d)
			}
			e := routeMeasure(row, prev)
			q.stats.Short += e.near
			q.stats.Long += e.far
			q.stats.Wide += e.wide
			if e.flip {
				q.stats.Flipped++
			}
			desc[i] |= e.compactTag()
			e.emit(out[:e.words()], row, prev)
			out = out[e.words():]
		}
	}
	if len(out) != 0 {
		panic("blockdot: compact route payload")
	}
	return p, nil
}

// Visit children in increasing order. Returning from a child reveals
// exactly where the parent's search must resume, including at a fork.
// Every listed candidate is checked at most once for a given parent.
// The output or one slab of scratch is the only mutable state.
func restoreRoute[T int32 | uint32](v []T, tags []uint32, radius int) {
	for root, t := range tags {
		if t>>28 != 0 || t&(routeLower|routeUpper) == 0 {
			continue
		}
		i, next := root, 0
		for {
			tag := tags[i]
			lo, hi := i, i+1
			if tag&routeLower != 0 {
				lo = max(0, i-radius)
			}
			if tag&routeUpper != 0 {
				hi = min(len(tags), i+radius+1)
			}
			j := max(lo, next)
			for ; j < hi; j++ {
				if j != i && j+int(int32(tags[j])>>28) == i {
					break
				}
			}
			if j >= hi {
				if i == root {
					break
				}
				i, next = i+int(int32(tag)>>28), i+1
				continue
			}
			src, dst := v[i*4:i*4+4], v[j*4:j*4+4]
			for d := range 4 {
				dst[d] = T(int32(dst[d]) + int32(src[d]))
			}
			i, next = j, 0
		}
	}
}

func (p *CompactRoute4) Mul4(dst []int32, b []int8, work []uint32) error {
	if p == nil || p.q.m == 0 || len(dst) != 4*p.q.m || len(b) != 4*p.q.k || len(work) < p.WorkLen4() {
		return ErrShape
	}
	q := &p.q
	data := q.data
	for h := 0; h < len(q.desc)/q.m; h++ {
		desc := q.desc[h*q.m : (h+1)*q.m]
		rhs := b[h*8192*4 : min(len(b), (h+1)*8192*4)]
		for i, t := range desc {
			var z [4]int32
			data = routeDot(&z, rhs, data, expandRoute(t))
			if h == 0 {
				copy(dst[4*i:4*i+4], z[:])
			} else if q.ring != 0 {
				for d := range 4 {
					work[4*i+d] = uint32(z[d])
				}
			} else {
				for d := range 4 {
					dst[4*i+d] += z[d]
				}
			}
		}
		if h == 0 {
			restoreRoute(dst, desc, p.radius)
		} else if q.ring != 0 {
			restoreRoute(work[:4*q.m], desc, p.radius)
			for i := range dst {
				dst[i] += int32(work[i])
			}
		}
	}
	return nil
}
