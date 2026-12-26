//go:build !armprobe

package indexpanel

import (
	"math/bits"
	"slices"
)

// Columns with equal signatures can be interchanged without affecting
// any sampled equation. Equality proposes a group, never certifies a row.
// A column is numbered by its rank in the sorted active set throughout.
type columnSignature [41]uint16
type groupPilot struct {
	occur [40][8]uint64
	count [40]int
}

func (p *groupPilot) vote(mask uint64) (int, int) {
	two, three := 0, 0
	for window := range 8 {
		var lo, mid, hi uint64
		for x := mask; x != 0; x &= x - 1 {
			v := p.occur[bits.TrailingZeros64(x)][window]
			hi ^= lo & mid & v
			mid ^= lo & v
			lo ^= v
		}
		two += bits.OnesCount64(mid &^ (lo | hi))
		three += bits.OnesCount64(lo & mid &^ hi)
	}
	if three > two {
		return 3, three
	}
	return 2, two
}

// Groups of six have either two or three points per row. Place the
// four larger quotas first. Use the smallest column as tie-breaker.
func (p *groupPilot) order(groups []uint64, n, width int) []byte {
	if len(groups)*width != n {
		return nil
	}
	var big, small []uint64
	var used uint64
	for _, mask := range groups {
		if bits.OnesCount64(mask) != width || mask&used != 0 {
			return nil
		}
		used |= mask
		q, v := p.vote(mask)
		if v <= 256 {
			return nil
		}
		if q == 3 {
			big = append(big, mask)
		} else {
			small = append(small, mask)
		}
	}
	if used != uint64(1)<<n-1 || (n == 36 && len(big) != 4) || (n != 36 && len(big) != 0) {
		return nil
	}
	less := func(x, y uint64) int { return bits.TrailingZeros64(x) - bits.TrailingZeros64(y) }
	slices.SortFunc(big, less)
	slices.SortFunc(small, less)
	order := make([]byte, 0, n)
	for _, g := range append(big, small...) {
		for x := g; x != 0; x &= x - 1 {
			order = append(order, byte(bits.TrailingZeros64(x)))
		}
	}
	return order
}

// In a 6 by 6 grid, two distinct cells have a unique signature sum
// exactly when they share a line. A diagonal shares its sum with the
// opposite diagonal. An accidental match is harmless after encoding.
func (p *groupPilot) grid(signatures []columnSignature) []byte {
	pairs := make(map[columnSignature]uint64, 405)
	for i, u := range signatures {
		for j, v := range signatures[:i] {
			var key columnSignature
			for k := range u {
				key[k] = (u[k] + v[k]) % smallPrime
			}
			_, seen := pairs[key]
			if seen {
				if pairs[key] == 0 {
					return nil
				}
				pairs[key] = 0
			} else {
				pairs[key] = 1<<i | 1<<j
			}
		}
	}
	if len(pairs) != 405 {
		return nil
	}
	var neighbors [36]uint64
	for _, pair := range pairs {
		if pair != 0 {
			a, b := bits.TrailingZeros64(pair), bits.Len64(pair)-1
			neighbors[a] |= 1 << b
			neighbors[b] |= 1 << a
		}
	}
	for _, set := range neighbors {
		if bits.OnesCount64(set) != 10 {
			return nil
		}
	}
	for candidates := neighbors[0]; candidates != 0; candidates &= candidates - 1 {
		b := bits.TrailingZeros64(candidates)
		line := neighbors[0]&neighbors[b] | 1 | 1<<b
		if bits.OnesCount64(line) != 6 {
			continue
		}
		var groups []uint64
		for x := line; x != 0; x &= x - 1 {
			j := bits.TrailingZeros64(x)
			groups = append(groups, 1<<j|neighbors[j]&^line)
		}
		if out := p.order(groups, 36, 6); out != nil {
			return out
		}
	}
	return nil
}

func smallBinomial(n, k int) int {
	result := 1
	for j := 1; j <= k; j++ {
		result = result * (n - j + 1) / j
	}
	return result
}

// A sample may merge several true groups. For small merged classes
// try all groups containing the first member. Otherwise only inspect
// those with low co-occurrence, spending at most 512 trials per split.
// Score by the number of sample rows with the same quota (2 or 3).
func (p *groupPilot) split(left uint64, width int) uint64 {
	start := bits.TrailingZeros64(left)
	type point struct{ index, cost int }
	others := make([]point, 0, bits.OnesCount64(left)-1)
	for x := left & (left - 1); x != 0; x &= x - 1 {
		j, both := bits.TrailingZeros64(x), 0
		for b, obs := range p.occur[start] {
			both += bits.OnesCount64(obs & p.occur[j][b])
		}
		others = append(others, point{j, 512*both - p.count[j]*p.count[start]})
	}
	slices.SortStableFunc(others, func(x, y point) int { return x.cost - y.cost })
	if smallBinomial(len(others), width-1) > 512 {
		others = others[:width+2]
	}
	best, score := uint64(0), -1
	var choose func(int, int, uint64)
	choose = func(pos, remaining int, g uint64) {
		if remaining == 0 {
			if _, v := p.vote(g); v > score {
				best, score = g, v
			}
			return
		}
		for i := pos; i <= len(others)-remaining; i++ {
			choose(i+1, remaining-1, g|1<<others[i].index)
		}
	}
	choose(0, width-1, 1<<start)
	return best
}

// Infer one of three template partitions using just eight windows.
// The actual active columns, counts and all row masks are supplied by
// the matrix. No family name, permutation or generator state is used.
func detectSubsetGroups(a projectionInput, live []byte, index *[256]byte) ([]byte, string) {
	n := len(live)
	width := map[int]int{32: 4, 36: 6, 40: 5}[n]
	if width == 0 || a.m < 64 {
		return nil, ""
	}
	s := sampleSpace{n: n}
	s.sample(a, index, RepairOptions{Windows: 8, RowsPerWindow: 64})
	var p groupPilot
	for window := range 8 {
		start := int(uint64(window) * uint64(a.m-64) / 7)
		for i := range 64 {
			for _, col := range a.row(start + i) {
				j := index[col]
				p.occur[j][window] |= 1 << i
				p.count[j]++
			}
		}
	}
	sig := make([]columnSignature, n)
	classes := make([]uint64, 0, n)
	for i := range sig {
		for k := 0; k <= n; k++ {
			sig[i][k] = s.basis[k][i]
		}
		found := false
		for j, g := range classes {
			if sig[bits.TrailingZeros64(g)] == sig[i] {
				classes[j] |= 1 << i
				found = true
				break
			}
		}
		if !found {
			classes = append(classes, 1<<i)
		}
	}
	var out []byte
	route := "equal"
	if n == 36 && len(classes) == 36 {
		out, route = p.grid(sig), "grid"
	} else {
		groups := make([]uint64, 0, n/width)
		for _, g := range classes {
			if bits.OnesCount64(g)%width != 0 {
				return nil, ""
			}
			for bits.OnesCount64(g) > width {
				h := p.split(g, width)
				groups = append(groups, h)
				g &^= h
				route = "split"
			}
			groups = append(groups, g)
		}
		out = p.order(groups, n, width)
	}
	if out == nil {
		return nil, ""
	}
	for i, x := range out {
		out[i] = live[x]
	}
	return out, route
}
