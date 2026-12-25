package residual

import "math/bits"

// Relative to the zero-rooted star, replacing the parent of child c by
// its neighbor changes its residual support by (mask - root[c]). Each
// such switch by itself is a valid tree. See docs/SEPARATION.md.
type starEdges struct {
	root  [][]uint64
	other []int
}

func (g *graph) starEdges() starEdges {
	s := starEdges{root: make([][]uint64, g.h+1), other: make([]int, 0, len(g.edges)-g.h)}
	for id, e := range g.edges {
		if e.u == 0 {
			s.root[e.v] = e.mask
		} else {
			s.other = append(s.other, id)
		}
	}
	return s
}

func (s starEdges) starCount(d int) []int64 {
	out := make([]int64, d)
	for _, v := range s.root[1:] {
		for j, word := range v {
			for ; word != 0; word &= word - 1 {
				out[64*j+bits.TrailingZeros64(word)]++
			}
		}
	}
	return out
}

// Changes are in {-1,0,+1}. In the common support of both changes the
// old bit is the sign bit. Cancellations can span machine words.
func mixedChange(a, a0, b, b0 []uint64) int64 {
	var v int64
	for i, x := range a {
		both := (x ^ a0[i]) & (b[i] ^ b0[i])
		v += int64(bits.OnesCount64(both) - 2*bits.OnesCount64(both&(a0[i]^b0[i])))
	}
	return v
}

// Try a separate certificate only when the four oriented switches per
// non-root edge pair fit the search budget. A false result is inconclusive.
func (p *problem) separated(limit int) (choice, choice, bool) {
	left, right := len(p.a.edges)-p.a.h, len(p.b.edges)-p.b.h
	if left != 0 && right > limit/4/left {
		return choice{}, choice{}, false
	}
	a, b := p.a.starEdges(), p.b.starEdges()
	for _, i := range a.other {
		x := p.a.edges[i]
		for _, j := range b.other {
			y := p.b.edges[j]
			for _, u := range [...]int32{x.u, x.v} {
				for _, v := range [...]int32{y.u, y.v} {
					if mixedChange(x.mask, a.root[u], y.mask, b.root[v]) != 0 {
						return choice{}, choice{}, false
					}
				}
			}
		}
	}
	return p.left(b.starCount(p.b.d)), p.right(a.starCount(p.a.d)), true
}
