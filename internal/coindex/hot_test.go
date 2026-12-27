package coindex

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func hotCheckAll(t *testing.T, data []byte, m int, ids []byte) hotEdges {
	t.Helper()
	if len(ids) > 32 {
		t.Fatal("test word width")
	}
	var g hotEdges
	g.scan(data, m, ids)
	words := make([]uint32, m)
	freq := map[uint32]int{}
	var counts []int
	for i := range ids {
		clear(words)
		for j := i; j < len(ids); j++ {
			clear(freq)
			b := ids[j]
			for row := range words {
				words[row] = words[row]<<1 | uint32(data[int(b/8)*m+row]>>(b&7)&1)
				freq[words[row]]++
			}
			v := g[voteIndex(i, j+1)]
			if len(freq) > HotSupport {
				if v != 0 {
					t.Fatal("admitted", m, i, j, len(freq))
				}
				break
			}
			counts = counts[:0]
			for _, f := range freq {
				counts = append(counts, f)
			}
			slices.Sort(counts)
			sum := 0
			for _, f := range counts[:max(0, len(counts)-256)] {
				sum += f
			}
			if int(v&1023) != len(counts) || hotErrors(v) != sum || (v&hotKnown != 0) != (len(counts) <= 256) {
				t.Fatal("histogram", m, i, j, len(counts), sum, v&1023, hotErrors(v))
			}
		}
	}
	return g
}

func TestHotTail(t *testing.T) {
	rng := rand.New(rand.NewPCG(20261228, 62831))
	for _, m := range []int{1, 255, 256, 257, 511, 768, 769, 2048, 16384} {
		data := make([]byte, 3*m)
		for i := range data {
			data[i] = byte(rng.Uint32())
		}
		order := make([]byte, 18)
		for i, j := range rng.Perm(24)[:len(order)] {
			order[i] = byte(j)
		}
		hotCheckAll(t, data, m, order)
	}
	// Cover all boundary counts, including the largest possible
	// discarded frequency, a single very frequent value and long gaps.
	const m = 16384
	for _, q := range []int{256, 257, 768, 769, 1536} {
		data := make([]byte, 2*m)
		for i := range m {
			v := i % q
			if q == 768 && i >= q {
				v = 0
			}
			data[i], data[i+m] = byte(v), byte(v>>8)
		}
		hotCheckAll(t, data, m, []byte{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15})
	}
	var g hotEdges
	g.put(0, 128, 768, (16384-256)*128, true)
	v := g[voteIndex(0, 128)]
	if v&1023 != 768 || v&hotKnown == 0 || hotErrors(v) != (16384-256)*128 {
		t.Fatal("packed range")
	}
}

func TestHotRefinement(t *testing.T) {
	// Compare every split of seventeen bits, independently charging
	// each unknown edge a deterministic number of extra errors.
	rng := rand.New(rand.NewPCG(3017, 964))
	ids := []byte{12, 4, 3, 7, 2, 10, 0, 1, 8, 14, 15, 6, 9, 5, 11, 13, 16}
	called, positiveGap := 0, 0
	for trial := range 9 {
		m := 3200 + trial*260
		data := make([]byte, m*3)
		for i := range m {
			x := rng.IntN(120)
			if i < 330+trial*100 {
				x = rng.IntN(1 << 17)
			}
			data[i], data[i+m], data[i+2*m] = byte(x), byte(x>>8), byte(x>>16)
		}
		g := hotCheckAll(t, data, m, ids)
		charge := func(i, j int) int {
			v := g[voteIndex(i, j)]
			return min((m-256)*(j-i), hotErrors(v)*(1+(trial+3*j+i)%5))
		}
		best, regular := 1<<30, 1<<30
		var cuts []int
		for mask := range 1 << (len(ids) - 1) {
			cost, i, ok := 0, 0, true
			var ends []int
			for j := 1; j <= len(ids); j++ {
				if j < len(ids) && mask>>(j-1)&1 == 0 {
					continue
				}
				q := int(g[voteIndex(i, j)] & 1023)
				if q == 0 {
					cost = 1 << 30
					break
				}
				if q > 256 {
					ok = false
				}
				cost += 6*m + min(256, q)*(12*((j-i+7)/8)+1) + 24*charge(i, j)
				ends = append(ends, j)
				i = j
			}
			if cost >= 1<<30 {
				continue
			}
			if ok {
				regular = min(regular, cost)
			}
			// Masks ascend in order of the highest differing cut.
			if cost < best || cost == best && len(ends) < len(cuts) {
				best, cuts = cost, ends
			}
		}
		prev, low := regular, 0
		for _, budget := range []int{1, 2, 4, 0} {
			seen := map[Interval]bool{}
			p, ok := PlanHot(data, m, ids, budget, func(x Interval) int {
				if seen[x] || x.Q <= 256 || x.Q != int(g[voteIndex(x.Start, x.End)]&1023) {
					t.Fatal("repeat", x)
				}
				seen[x] = true
				called++
				return charge(x.Start, x.End)
			})
			if !ok || p.Lower > best || p.Fee < best || p.Fee > prev || p.Lower < low || len(seen) != p.Evaluated || budget > 0 && p.Rounds > budget {
				t.Fatal("bounds", trial, budget, p, best, regular)
			}
			if p.Lower < p.Fee {
				positiveGap++
			}
			prev, low = p.Fee, p.Lower
			if budget == 0 {
				if p.Fee != best || p.Lower != best || p.Count != len(cuts) {
					t.Fatal("optimum", trial, p, best, cuts)
				}
				for i, end := range cuts {
					if p.Parts[i].End != end {
						t.Fatal("tie", trial, p, cuts)
					}
				}
			}
		}
	}
	if called == 0 || positiveGap == 0 {
		t.Fatal("inactive refinement fixture", called, positiveGap)
	}
}

func TestHotLimits(t *testing.T) {
	pass := func(Interval) int { return 0 }
	for _, b := range [][]byte{nil, {1, 1}, {8}, {255}, make([]byte, 129)} {
		if _, ok := PlanHot([]byte{0}, 1, b, 1, pass); ok {
			t.Fatal(b)
		}
	}
	for _, m := range []int{0, -1, 2, 16385} {
		if _, ok := PlanHot([]byte{0}, m, []byte{0}, 1, pass); ok {
			t.Fatal(m)
		}
	}
	if _, ok := PlanHot([]byte{1}, 1, []byte{0}, -1, pass); ok {
		t.Fatal("negative budget")
	}
	if _, ok := PlanHot([]byte{1}, 1, []byte{0}, 1, nil); ok {
		t.Fatal("missing evaluator")
	}
	// An interval containing 257 masks, one of them rare. Reject an
	// evaluator whose answer contradicts either known bound.
	const m = 4096
	a := make([]byte, 2*m)
	for i := range m {
		a[i] = byte(i)
	}
	a[m] = 1
	for _, bad := range []int{-1, 0, (m-256)*9 + 1} {
		if _, ok := PlanHot(a, m, []byte{0, 1, 2, 3, 4, 5, 6, 7, 8}, 0, func(Interval) int { return bad }); ok {
			t.Fatal("bad refinement", bad)
		}
	}
}
