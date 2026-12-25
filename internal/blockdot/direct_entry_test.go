//go:build armprobe || chainbench

package blockdot

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func TestDirectAddresses(t *testing.T) {
	seen := make(map[uint32]bool)
	for c := 0; c <= sliceSlots/8; c++ {
		last := sliceSlots - 8*c
		if c > 0 {
			last = min(last, 116)
		}
		for n := 0; n <= last; n++ {
			tag := directCode(c, n)
			if seen[tag] || tag&(denseFlag|mixedFlag) != 0 || directSplit(int(tag)) != c<<16|n {
				t.Fatal("tag", tag, c, n)
			}
			seen[tag] = true
			if tag == 0 {
				if n+c != 0 {
					t.Fatal("empty tag")
				}
				continue
			}
			// Execute the same signed transitions as the linked A32
			// loop without using the decoding formula above.
			x := int32(tag)
			offset := int(x&255) - 79
			if x&255 == 0 {
				starts := 0
				for x > 0 {
					starts++
					x -= 1 << 20
				}
				if starts != c {
					t.Fatal("prefix loop")
				}
				if x == 0 {
					if n != 0 {
						t.Fatal("early exit")
					}
					continue
				}
				x = -x
				offset = int((x>>8)&255) - 1
			} else if c != 0 {
				t.Fatal("missed prefix")
			}
			if offset < 0 || offset > 63 || offset%9 != 0 {
				t.Fatal("address", c, n, offset)
			}
			got := -offset / 9
			for x >= 0 {
				got += 8
				x -= 1 << 16
			}
			if got != n {
				t.Fatal("wrong suffix", got, c, n)
			}
		}
	}
}

type segmentOption struct{ groups, loose int }

func costOf(groups, loose int) int {
	if groups == 0 {
		return 0
	}
	// Count directly: 70+2 per compressed octet, 2 instructions
	// after the last, and 3 more to go on to a nonempty suffix.
	newCost := 72*groups + 2
	if loose > 0 {
		newCost += 3
	}
	return newCost - 74*groups
}

func evaluatePolicy(t *testing.T, options []segmentOption, mode int) (int, int) {
	s := sparseEncoding{mode: mode}
	for _, x := range options {
		n := s.survey(x.groups, x.loose)
		s.groups += n
		s.saved += 2 * n
	}
	s.finish()
	cost, total := 0, 0
	for _, x := range options {
		tag := uint32(x.groups<<16 | x.loose)
		if x.groups > 0 {
			tag |= rearrange
		}
		chosen := s.choose(tag)
		if chosen != tag && chosen != uint32(8*x.groups+x.loose) {
			t.Fatal("bad selection")
		}
		g, l := int(chosen>>16), int(chosen&65535&^rearrange)
		cost += costOf(g, l)
		total += g
	}
	if total != s.groups || s.saved != 2*total || s.quota != [2]int{} {
		t.Fatal("budget", s)
	}
	return total, cost
}

func TestDirectBudgetOptimum(t *testing.T) {
	rng := rand.New(rand.NewPCG(8192, 9403))
	for trial := range 2048 {
		options := make([]segmentOption, 1+rng.IntN(12))
		for i := range options {
			g, l := rng.IntN(5), rng.IntN(3)
			if g == 0 {
				l++
			}
			options[i] = segmentOption{g, l}
		}
		maxAny, maxAllowed, bestCost, bestTie := 0, 0, 0, 0
		for choices := range 1 << len(options) {
			groups, cost := 0, 0
			for i, x := range options {
				if choices>>i&1 != 0 {
					groups += x.groups
					cost += costOf(x.groups, x.loose)
				}
			}
			maxAny = max(maxAny, groups)
			if cost <= 0 {
				maxAllowed = max(maxAllowed, groups)
			}
			if cost < bestCost || cost == bestCost && groups > bestTie {
				bestCost, bestTie = cost, groups
			}
		}
		all, _ := evaluatePolicy(t, options, DirectAll)
		budget, spent := evaluatePolicy(t, options, DirectBudget)
		local, minimum := evaluatePolicy(t, options, DirectLocal)
		if all != maxAny || budget != maxAllowed || spent > 0 || local != bestTie || minimum != bestCost {
			t.Fatal(trial, options, maxAny, maxAllowed, bestCost, bestTie, all, budget, spent, local, minimum)
		}
	}
}

func checkDirectBytes(t *testing.T, a []int8, m, k int) {
	t.Helper()
	raw, err := PackOctets4(a, m, k, Words8)
	if err != nil {
		t.Fatal(err)
	}
	ref, err := PackOctets4(a, m, k, Right8)
	if err != nil {
		t.Fatal(err)
	}
	last := raw.Bytes()
	for _, mode := range []int{DirectLocal, DirectBudget, DirectAll} {
		q, err := prepareFrameStream(a, m, k, mode)
		if err != nil {
			t.Fatal(err)
		}
		if q.Bytes() > last || q.Bytes() != raw.Bytes()-8*q.Groups() || q.Records() != raw.Records() ||
			q.EntryCounts() != raw.EntryCounts() || mode == DirectAll && q.Groups() != ref.Groups() ||
			len(q.p.sparse) != cap(q.p.sparse) || !slices.Equal(q.p.dense, raw.p.dense) {
			t.Fatal("inconsistent sizes", m, k, mode)
		}
		last = q.Bytes()
		x, e, z, w := raw.p.sparse, raw.p.outside, q.p.sparse, q.p.outside
		cost := 0
		for i, d := range raw.p.desc {
			n, xe := nextCount(d, e)
			v, xw := nextCount(q.p.desc[i], w)
			e, w = xe, xw
			count := q.unpackCount(v)
			r, l := count>>16, count&65535
			cost += costOf(r, l)
			if n != 8*r+l || mode == DirectLocal && costOf(r, l) > 0 {
				t.Fatal("counts", mode, i)
			}
			got := make([]uint32, 0, n)
			anchor := uint32(0)
			for range r {
				anchor += z[0] >> 20
				slots := [8]uint32{0, z[0] >> 14 & 63, z[0] & 127, z[0] >> 7 & 127,
					z[5] & 255, z[5] >> 8 & 255, z[5] >> 16 & 255, z[5] >> 24}
				if !validRight(slots) {
					t.Fatal("bad short group", slots)
				}
				for j, u := range slots {
					weights := z[1+j/2] >> uint(j%2*8)
					got = append(got, (anchor+u)<<20|weights&255|(weights>>16&255)<<8)
				}
				z = z[6:]
			}
			got = append(got, z[:l]...)
			slices.Sort(got)
			if !slices.Equal(got, x[:n]) {
				t.Fatal("data", mode, m, k, i)
			}
			x, z = x[n:], z[l:]
		}
		if len(x)+len(z)+len(e)+len(w) != 0 || mode != DirectAll && cost > 0 {
			t.Fatal("unfinished", mode, cost)
		}
	}
}

func TestDirectBytes(t *testing.T) {
	for _, n := range []int{0, 1, 7, 8, 9, 16} {
		checkDirectBytes(t, pairsOfOctets(24576, 2, n), 64, 24576)
	}
	rng := rand.New(rand.NewPCG(468, 237))
	for _, k := range []int{1, 2, 4, 77, 513, 2048, 8190, 8191, 8192, 8193, 17523} {
		const m = 55
		a := make([]int8, m*k)
		for i := range a {
			if rng.IntN(1<<((i/k)%11)) == 0 {
				a[i] = int8(rng.Uint32())
			}
		}
		checkDirectBytes(t, a, m, k)
	}
}
