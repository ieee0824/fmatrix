package rankpack

import "sort"

// ChainLaw is a constructive certificate for a line of any number of
// positions. Rises contains the first position counts at which R-C
// reaches 1 through len(Rises). The list repeats shifted by Period.
// Rank points in a tail are followed by Holes unused positions.
// See RANK_CHAIN.md for the proof.
type ChainLaw struct {
	Rank   int
	Holes  uint64
	Period uint64
	Rises  []uint64
}

// At uses the number of positions, not the width.
func (c ChainLaw) At(positions uint64) uint64 {
	end := positions % c.Period
	i := sort.Search(len(c.Rises), func(i int) bool { return c.Rises[i] > end })
	return positions/c.Period*uint64(len(c.Rises)) + uint64(i)
}

// ChainGap seeks a periodic placement with a variable number of tail
// points, carried between adjacent blocks. A false result is inconclusive.
// It is sufficient to test k residues and two groups at each residue.
// Local witness coordinates must fit uint32, not the period or full line.
func ChainGap(limits []uint32) (ChainLaw, bool) {
	if RatioLimit(limits) != 2 {
		return ChainLaw{}, false
	}
	k := len(limits) + 1
	cost := make([]uint64, k)
	best := 1
	for i, x := range limits {
		j := i + 1
		cost[j] = uint64(x) - uint64(i)
		if cost[j]*uint64(best) < cost[best]*uint64(j) {
			best = j
		}
	}
	for b := 1; b < k; b++ {
		if cost[b]*uint64(best) != cost[best]*uint64(b) {
			continue
		}
		if c, ok := proveChain(limits, cost, b); ok {
			return c, true
		}
	}
	return ChainLaw{}, false
}

func proveChain(d []uint32, cost []uint64, b int) (ChainLaw, bool) {
	k, a := len(d)+1, cost[b]
	// The last point in either local construction has position
	// 2*k-1 + at most ceil(k/b)*a, after removing the carry.
	ku, bu := uint64(k), uint64(b)
	if 2*ku+((ku+bu-1)/bu)*a > 1<<32 {
		return ChainLaw{}, false
	}
	h := make([]uint64, b)
	h[b-1] = a
	for s := b - 2; s >= 0; s-- {
		h[s] = min(h[s+1], cost[s+1])
	}
	holes := func(n uint64) uint64 {
		if n == 0 {
			return 0
		}
		return (n-1)/bu*a + h[(n-1)%bu]
	}
	// Every interval pays at least the increase in the potential,
	// even if we credit it with its full capacity of j marked points.
	for s := uint64(0); s <= bu; s++ {
		base := holes(s)
		for j := 1; j < k; j++ {
			if holes(s+uint64(j)) > base+cost[j] {
				return ChainLaw{}, false
			}
		}
	}
	out := ChainLaw{Rank: b, Holes: a}
	local := make([]uint32, 2*k)
	for s := 0; ; {
		for i := 0; i < k-s; i++ {
			local[i] = uint32(i)
		}
		for _, last := range []bool{false, true} {
			for j := 0; j < k+s; j++ {
				pad := uint64(j/b) * a
				if last {
					pad = 0
					if j > s {
						pad = h[s]
					}
				}
				local[k-s+j] = uint32(uint64(k-s+j) + pad)
			}
			if len(PackDistances(local, d)) != 2 {
				return ChainLaw{}, false
			}
		}
		g := uint64(len(out.Rises)) + 1
		out.Rises = append(out.Rises, 2*ku*g+holes(ku*(g-1)+1))
		s = int((uint64(s) + ku) % bu)
		if s == 0 {
			out.Period = 2*ku*g + (ku*g/bu)*a
			return out, true
		}
	}
}
