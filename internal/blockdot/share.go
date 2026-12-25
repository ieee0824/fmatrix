//go:build armprobe || chainbench

package blockdot

import "math"

// ShareRule selects how to split columns and price the table entries.
// Storage, logical array traffic and the A32 instruction model use the same product.
type ShareRule uint8

const (
	ShareDirect ShareRule = iota
	ShareFixed4
	ShareAfter // take the all-dictionary cuts, then reprice the sets
	Share64
	Share256
	ShareSorted
	ShareTraffic
	ShareOrderedTraffic
	ShareBalanced // 7 times storage plus 2 times logical array traffic
	ShareA32      // instruction model for the ARMv6 kernel
	ShareGuarded  // minimize 7C+2A without increasing either cost within any class
)

// Share4 uses Cut4's dictionary and index arrays but different headers.
// Last row bit | 11 reference bits | 12 direct bits | coefficient.
// Header reservations depend only on the uncompressed row, not the cuts.
type Share4 struct {
	table  Cut4
	direct []uint16
}

func (p *Share4) Bytes() int    { return p.table.Bytes() + 2*len(p.direct) }
func (p *Share4) WorkLen4() int { return p.table.WorkLen4() }

type shareGroup struct {
	items, direct, refs int
}

const shareChunk = 4094

func (p *Share4) allocate(src []uint32, groups []shareGroup, d, terms int) {
	h := 0
	for _, n := range groups {
		h += max(1, (n.items+shareChunk-1)/shareChunk)
	}
	q := &p.table
	q.headers = make([]uint32, h)
	q.size = make([]uint16, d)
	q.positions = make([]uint16, terms)
	at, u, v := 0, 0, 0
	for i, row := range groups {
		a, b := row.direct, row.refs
		groups[i].direct, groups[i].refs = u, v
		u += a
		v += b
		// One entry consumes at least two original positions. Thus
		// ceil(items/4094) slots always suffice for both counters.
		for j := max(1, (row.items+shareChunk-1)/shareChunk); j > 0; j-- {
			da, db := min(shareChunk, a), min(shareChunk/2, b)
			q.headers[at] = uint32(uint8(src[i])) | uint32(da)<<8 | uint32(db)<<20
			a, b = a-da, b-db
			at++
		}
		if a != 0 || b != 0 {
			panic("blockdot: header capacity")
		}
		q.headers[at-1] |= src[i] & cutLast
	}
	q.refs = make([]uint16, v)
	p.direct = make([]uint16, u)
}

func sharePositions(dst []uint16, pool []cutNode, node int) {
	for i := len(dst) - 1; node != 0; i, node = i-1, pool[node].parent {
		dst[i] = uint16(pool[node].column)
	}
}

// A selector may turn a whole terminal class into direct entries by
// setting its negative slot count to zero. It sees the same traversal
// in both passes. Nil uses the original uniform price.
type shareDecisions func(block int, pool []cutNode, path, active []int)

func (p *Share4) encode(ptr, ids, ends []int, src []uint32, groups []shareGroup, price sharePrice) bool {
	return p.encodeSelected(ptr, ids, ends, src, groups, price, nil)
}

func (p *Share4) encodeSelected(ptr, ids, ends []int, src []uint32, groups []shareGroup, price sharePrice, choose shareDecisions) bool {
	peak, start := 0, 0
	for _, end := range ends {
		peak = max(peak, ptr[end]-ptr[start])
		start = end
	}
	if peak >= math.MaxInt/40 {
		return false
	}
	pool := make([]cutNode, peak+1)
	path := make([]int, len(src))
	active := make([]int, 0, min(len(src), peak))
	q := &p.table
	d, terms := 0, 0
	for pass := 0; pass < 2; pass++ {
		if pass == 1 {
			p.allocate(src, groups, d, terms)
		}
		start, d, terms = 0, 0, 0
		for block, end := range ends {
			active = cutPaths(pool, path, active, ptr, ids, start, end)
			// Negative slots count occurrences. The trie is complete:
			// no further edges are needed before the next cut.
			for _, g := range active {
				pool[path[g]].slot--
			}
			if choose != nil {
				choose(block, pool, path, active)
			}
			for _, g := range active {
				node := path[g]
				path[g] = 0
				x := &pool[node]
				n := x.terms
				s := &groups[g]
				if x.slot == 0 || (choose == nil && x.slot < 0 && price.gain(-x.slot, n) <= 0) {
					if pass == 1 {
						sharePositions(p.direct[s.direct:s.direct+n], pool, node)
					}
					s.direct += n
					continue
				}
				if x.slot < 0 {
					d++
					if d > 65536 {
						return false
					}
					x.slot = d
					if pass == 1 {
						q.size[d-1] = uint16(n)
						sharePositions(q.positions[terms:terms+n], pool, node)
					}
					terms += n
				}
				if pass == 1 {
					q.refs[s.refs] = uint16(x.slot - 1)
				}
				s.refs++
			}
			start = end
		}
	}
	return true
}

func (p *Share4) encodeDirect(ptr, ids []int, headers []uint32, groups []shareGroup) {
	for i := range groups {
		groups[i].direct = groups[i].items
	}
	p.allocate(headers, groups, 0, 0)
	for j := range p.table.k {
		for _, g := range ids[ptr[j]:ptr[j+1]] {
			p.direct[groups[g].direct] = uint16(j)
			groups[g].direct++
		}
	}
}

func TryShare4(src []int8, m, k int, rule ShareRule) *Share4 {
	return packShare4(src, m, k, rule, false, false)
}

// TryLatticeShare4 keeps the original representation and tie order
// for storage and traffic objectives, including guarded sharing.
func TryLatticeShare4(src []int8, m, k int, rule ShareRule) *Share4 {
	if rule < Share256 || rule > ShareBalanced && rule != ShareGuarded {
		return nil
	}
	return packShare4(src, m, k, rule, true, false)
}

// TryPrunedShare4 leaves every output array and tie unchanged, screening
// whole virtual rows just for the fixed-order boundary search.
func TryPrunedShare4(src []int8, m, k int, rule ShareRule) *Share4 {
	switch rule {
	case Share256, ShareTraffic, ShareBalanced, ShareA32, ShareGuarded:
		return packShare4(src, m, k, rule, false, true)
	default:
		return nil
	}
}

func packShare4(src []int8, m, k int, rule ShareRule, lattice, prune bool) *Share4 {
	if rule > ShareGuarded || !cutShape(src, m, k) {
		return nil
	}
	ptr, ids, headers := cutColumns(src, m, k)
	p := &Share4{table: Cut4{m: m, k: k}}
	groups := make([]shareGroup, len(headers))
	for _, g := range ids {
		groups[g].items++
	}
	if rule == ShareDirect {
		p.encodeDirect(ptr, ids, headers, groups)
		return p
	}
	var ends, order []int
	var cost int64
	price := rule.price()
	switch rule {
	case ShareFixed4:
		ends = make([]int, (k+3)/4)
		for i := range ends {
			ends[i] = min(k, 4*(i+1))
		}
	case ShareAfter:
		ends, _ = cutSearch(ptr, ids, len(headers), 256)
	default:
		limit := 256
		if rule == ShareSorted || rule == ShareOrderedTraffic {
			ptr, ids, order = cutPermute(ptr, ids)
		} else if rule == Share64 {
			limit = 64
		}
		if prune {
			ends, cost = sharePruned(ptr, ids, len(headers), limit, price)
		} else if lattice {
			ends, cost = shareLattice(ptr, ids, len(headers), limit, price)
		} else {
			ends, cost = sharePlan(ptr, ids, len(headers), limit, price)
		}
	}
	if !p.encode(ptr, ids, ends, headers, groups, price) {
		return nil
	}
	if order != nil {
		for i, j := range p.direct {
			p.direct[i] = uint16(order[j])
		}
		for i, j := range p.table.positions {
			p.table.positions[i] = uint16(order[j])
		}
	}
	actual := int64(price.point)*int64(len(p.direct)) + int64(price.reference)*int64(len(p.table.refs))
	for _, size := range p.table.size {
		actual += int64(price.opening(int(size)))
	}
	if actual > int64(price.point)*int64(len(ids)) || rule >= Share64 && actual != cost {
		panic("blockdot: shared price")
	}
	return p
}

func (p *Share4) MulGo4(dst []int32, b []int8, w []uint32) error {
	if p == nil || !p.table.valid(dst, b, w) {
		return ErrShape
	}
	return applyShareGo(&p.table, p.direct, false, dst, b, w)
}

func applyShareGo(q *Cut4, direct []uint16, interleaved bool, dst []int32, b []int8, w []uint32) error {
	q.makeSums(b, w)
	var y [4]int32
	at, u, out := 0, 0, 0
	for _, h := range q.headers {
		a, r := int(h>>8&4095), int(h>>20&2047)
		var acc [4]int32
		for _, ref := range q.refs[at : at+r] {
			for j := range 2 {
				t := w[2*int(ref)+j]
				acc[j] += int32(int16(t))
				acc[j+2] += int32(int16(t >> 16))
			}
		}
		at += r
		if interleaved {
			direct, u = q.refs, at
			at += a
		}
		for _, j := range direct[u : u+a] {
			flexAdd(&acc, 1, b[4*int(j):])
		}
		u += a
		for j := range 4 {
			y[j] += acc[j] * int32(int8(h))
		}
		if h&cutLast != 0 {
			copy(dst[out:out+4], y[:])
			out += 4
			y = [4]int32{}
		}
	}
	return nil
}
