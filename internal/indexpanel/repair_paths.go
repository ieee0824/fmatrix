//go:build !armprobe || (cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && corpus128probe && widekeysprobe && suffixesprobe && peelprobe && anchorprobe && tagsprobe && votesprobe && gridprobe && duoprobe && pathsprobe)

package indexpanel

import "math/bits"

// Each row is either one undirected unit edge, or the two terminal
// edges of a zero. Row numbers fit uint16 even when the count is 65536.
type repairGraph struct {
	rows   []peelMask
	active peelMask
	sides  [2]peelTable
	index  [2][]uint16
	begin  [2][257]int
	queue  [512]uint16
}

// Both label alphabets start at 0 and have no gaps. The caller's
// slices are only used during preparation; emitPeel copies both codes.
func (g *repairGraph) build(rows []peelMask, active peelMask, left, right []byte) bool {
	if len(rows) == 0 || len(rows) > 65536 || len(left) != len(rows) || len(right) != len(rows) {
		return false
	}
	g.rows, g.active = rows, active
	for s, code := range [2][]byte{left, right} {
		start := &g.begin[s]
		clear(start[:])
		for _, label := range code {
			start[int(label)+1]++
		}
		n := 256
		for start[n] == 0 {
			n--
		}
		for i := 1; i <= n; i++ {
			if start[i] == 0 {
				return false
			}
			start[i] += start[i-1]
		}
		next := *start
		ids := make([]uint16, len(rows))
		for e, label := range code {
			ids[next[label]] = uint16(e)
			next[label]++
		}
		g.index[s] = ids
		g.sides[s] = peelTable{make([]peelMask, n), code}
	}
	return true
}

func (g *repairGraph) incident(v int) []uint16 {
	s, k := v>>8, v&255
	return g.index[s][g.begin[s][k]:g.begin[s][k+1]]
}

func (g *repairGraph) other(v, e int) int {
	s := 1 - (v >> 8)
	return 256*s + int(g.sides[s].code[e])
}

// Classify all 128 columns together, before allocating any flow state.
// The source-side bits are 1-P on the left and D on the right.
// A reachable sink certifies at least one correction in that column.
func (g *repairGraph) classify() peelMask {
	var seen [512]peelMask
	var pending [512]bool
	head, end := 0, 0
	for e, x := range g.rows {
		i := g.sides[0].code[e]
		seen[i] = anchorOr(seen[i], tagRemove(g.active, x))
	}
	for i := range g.sides[0].terms {
		if seen[i] != (peelMask{}) {
			g.queue[end] = uint16(i)
			pending[i] = true
			end++
		}
	}
	for head < end {
		i := int(g.queue[head&511])
		head++
		pending[i] = false
		for _, e := range g.incident(i) {
			j := g.other(i, int(e))
			add := anchorAnd(seen[i], g.rows[e])
			value := anchorOr(seen[j], add)
			if value == seen[j] {
				continue
			}
			seen[j] = value
			if !pending[j] {
				g.queue[end&511] = uint16(j)
				end++
				pending[j] = true
			}
		}
	}
	var conflict peelMask
	for e, x := range g.rows {
		u := g.sides[1].code[e]
		conflict = anchorOr(conflict, tagRemove(seen[256+int(u)], x))
	}
	for i := range g.sides[0].terms {
		g.sides[0].terms[i] = tagRemove(g.active, seen[i])
	}
	copy(g.sides[1].terms, seen[256:])
	return conflict
}

// State for a one: 1 = left to right, 2 = right to left, 0 = unused.
// State for a zero: bit 0 and bit 1 record the two terminal edges.
// Do not disable both when either endpoint has been used.
func (g *repairGraph) augment(flow []byte, parent *[512]int32, h int, mask uint32) bool {
	for i := range parent {
		parent[i] = -1
	}
	end := 0
	for e, x := range g.rows {
		if x[h]&mask != 0 || flow[e]&1 != 0 {
			continue
		}
		i := g.sides[0].code[e]
		if parent[i] < 0 {
			g.queue[end] = uint16(i)
			end++
			parent[i] = int32(e)
		}
	}
	for head := 0; head < end; head++ {
		i := int(g.queue[head])
		forward := byte(1) << (i >> 8)
		for _, id := range g.incident(i) {
			e := int(id)
			if flow[e]&forward != 0 {
				continue
			}
			if g.rows[e][h]&mask == 0 {
				if i < 256 {
					continue
				}
				flow[e] |= 2
				for {
					e = int(parent[i])
					if g.rows[e][h]&mask == 0 {
						flow[e] |= 1
						return true
					}
					// A reverse traversal cancels an existing unit.
					if flow[e] != 0 {
						flow[e] = 0
					} else {
						flow[e] = byte(2) >> (i >> 8)
					}
					i = g.other(i, e)
				}
			}
			j := g.other(i, e)
			if parent[j] < 0 {
				parent[j] = int32(e)
				g.queue[end] = uint16(j)
				end++
			}
		}
	}
	return false
}

// Return the minimum or a proved lower bound strictly above the limit.
// Each unfinished conflicting column still costs at least one.
func (g *repairGraph) solve(limit int) (int, bool) {
	bad := g.classify()
	remaining := bad.width()
	if remaining == 0 || remaining > limit {
		return remaining, remaining == 0
	}
	flow := make([]byte, len(g.rows))
	var parent [512]int32
	total := 0
	for h, v := range bad {
		for v != 0 {
			mask := uint32(1) << bits.TrailingZeros32(v)
			v &= v - 1
			remaining--
			clear(flow)
			for g.augment(flow, &parent, h, mask) {
				total++
				if total+remaining > limit {
					return total + remaining, false
				}
			}
			for side := range g.sides {
				for i := range g.sides[side].terms {
					term := &g.sides[side].terms[i]
					term[h] &^= mask
					if (parent[256*side+i] >= 0) == (side == 1) {
						term[h] |= mask
					}
				}
			}
		}
	}
	return total, true
}
