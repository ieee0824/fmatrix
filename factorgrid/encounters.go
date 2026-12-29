package factorgrid

import (
	"math/bits"
	"slices"
)

// The full layers contain at least C(2r,r)^2 entries. Even r=17
// exceeds the addressable size for signed 64-bit elements.
const profileLimit = 17

type encounters [profileLimit]uint32

// Suppress loops in the co-occurrence graph of two rows. Consecutive
// labels at distance one give every edge of a simple path, since a
// single exchange can alter the distance by at most one.
func (g *encounters) link(i, j int) {
	if i != j {
		g[i] |= 1 << j
		g[j] |= 1 << i
	}
}

// Read either orientation of a spanning path. A proper path and a
// disjoint cycle must not be mistaken for a path covering all values.
func (g encounters) path(values []uint64) []uint64 {
	a, leaves := -1, 0
	for i := range values {
		switch bits.OnesCount32(g[i]) {
		case 1:
			if a < 0 {
				a = i
			}
			leaves++
		case 2:
		default:
			return nil
		}
	}
	if leaves != 2 {
		return nil
	}
	route := make([]uint64, 0, len(values))
	prev := uint32(0)
	for {
		route = append(route, values[a])
		m := g[a] &^ prev
		if m == 0 {
			break
		}
		prev = 1 << a
		a = bits.TrailingZeros32(m)
	}
	if len(route) != len(values) {
		return nil
	}
	return route
}

// For valid inputs the graph only depends on the distance h of the
// two row labels. Compare whole graphs before tracing their paths.
func (z leveled) routes() [][]uint64 {
	palette := make([]uint64, 0, profileLimit)
	for j := range z.cols {
		a := z.cell(0, j)
		if slices.Contains(palette, a) {
			continue
		}
		if len(palette) == profileLimit {
			return nil
		}
		palette = append(palette, a)
	}
	if len(palette) < 2 {
		return nil
	}
	slices.Sort(palette)
	ref := make([]int, z.cols)
	for j := range ref {
		ref[j] = slices.Index(palette, z.cell(0, j))
	}
	var seen []encounters
	var out [][]uint64
	for i := 1; i < z.rows; i++ {
		var g encounters
		for j, u := range ref {
			v := slices.Index(palette, z.cell(i, j))
			if v < 0 {
				return nil
			}
			g.link(u, v)
		}
		if slices.Contains(seen, g) {
			continue
		}
		if len(seen) == len(palette) {
			return nil
		}
		seen = append(seen, g)
		if p := g.path(palette); p != nil {
			// At most two distances can produce a spanning path. Keep
			// both orientations, including the exceptional second path.
			if len(out) == 4 {
				return nil
			}
			out = append(out, p)
			r := slices.Clone(p)
			slices.Reverse(r)
			out = append(out, r)
		}
	}
	return out
}

// Match copies by cells believed to be distance zero. A physical row
// either opens a new class of columns or must agree with the previous
// owner. The full verifier checks missing and extra matches as well.
func (z leveled) match(value uint64) (pairing, bool) {
	p := pairing{row: make([]int, z.rows), col: make([]int, z.cols)}
	for j := range p.col {
		p.col[j] = -1
	}
	for i := range z.rows {
		id := -1
		for j := range z.cols {
			if z.cell(i, j) != value {
				continue
			}
			if id < 0 {
				id = p.col[j]
				if id < 0 {
					id = len(p.rr)
					p.rr = append(p.rr, i)
					p.cc = append(p.cc, j)
				}
			}
			if p.col[j] >= 0 && p.col[j] != id {
				return pairing{}, false
			}
			p.col[j] = id
		}
		if id < 0 {
			return pairing{}, false
		}
		p.row[i] = id
	}
	if len(p.rr) < 2 || slices.Contains(p.col, -1) {
		return pairing{}, false
	}
	return p, true
}
