//go:build armprobe || chainbench

package blockdot

import (
	"math/bits"
	"math/rand/v2"
	"slices"
	"testing"
)

func pruneTestPrices() [4]sharePrice {
	return [4]sharePrice{shareStorage(), shareAccess(), shareBalance(), shareInstructions()}
}

func pruneTestAdjusted(point int) sharePrice {
	p := shareInstructions()
	p.point, p.minimum = point, 4
	return p
}

// Include a zero or negative denominator, a large price correction,
// and the non-affine odd/even build cost of the normal ARM model.
func TestSharePruneNeed(t *testing.T) {
	prices := pruneTestPrices()
	for _, p := range append(prices[:], pruneTestAdjusted(70), pruneTestAdjusted(72), pruneTestAdjusted(201)) {
		var h sharePruneNeed
		h.prepare(256, p)
		var possible [257]bool
		for n := 1; n <= 256; n++ {
			for f := 1; f <= 256; f++ {
				if f >= 2 && n >= 2 && p.point*f*n > p.reference*f+p.opening(n) {
					possible[f] = true
				}
				if (f >= h[n]) != possible[f] {
					t.Fatal("frequency threshold", p, f, n, h[n])
				}
			}
		}
	}
}

type pruneTestStats struct {
	inputs, partitions, widths, active, repeat int
	kept, needed, mixed, improved              [4]int
}

// Enumerate the exact supports in every interval. In addition to
// computing its price, record EVERY row that could benefit in some
// interval, even one absent from the optimal partition.
func (s *pruneTestStats) check(t *testing.T, rows []uint16, k int) {
	prices := pruneTestPrices()
	var cost [9][9][4]int
	var needed [9][4]uint16
	var repeated [9]uint16
	for i := range k {
		for j := i + 1; j <= k; j++ {
			var sets, members [12]uint16
			n := 0
			for g, r := range rows {
				x := (r >> i) & ((1 << (j - i)) - 1)
				if x == 0 {
					continue
				}
				id := slices.Index(sets[:n], x)
				if id < 0 {
					id = n
					sets[n] = x
					n++
				}
				members[id] |= 1 << g
			}
			for id, x := range sets[:n] {
				f, u := bits.OnesCount16(members[id]), bits.OnesCount16(x)
				if f >= 2 && u >= 2 {
					repeated[j-i] |= members[id]
				}
				for m, p := range prices {
					raw := p.point * f * u
					table := p.reference*f + p.opening(u)
					if f >= 2 && u >= 2 && table < raw {
						needed[j-i][m] |= members[id]
						raw = table
					}
					cost[i][j][m] += raw
				}
			}
		}
	}
	// All cut masks in ascending order. At equal cost and block count
	// this order already prefers the longer block at the last difference.
	var best [9][4]struct{ cost, n, mask int }
	for mask := 0; mask < 1<<(k-1); mask++ {
		last, longest := 0, 0
		var sum [4]int
		for j := 1; j <= k; j++ {
			if j < k && mask>>(j-1)&1 == 0 {
				continue
			}
			for m, c := range cost[last][j] {
				sum[m] += c
			}
			longest = max(longest, j-last)
			last = j
		}
		count := bits.OnesCount(uint(mask)) + 1
		for limit := longest; limit <= k; limit++ {
			for m, v := range sum {
				b := &best[limit][m]
				if b.n == 0 || v < b.cost || v == b.cost && count < b.n {
					b.cost, b.n, b.mask = v, count, mask
				}
			}
		}
		s.partitions++
	}
	ptr, ids := shareTestColumns(rows, k)
	for l := 1; l <= k; l++ {
		repeated[l] |= repeated[l-1]
		s.repeat += bits.OnesCount16(repeated[l])
		s.widths++
		for m, p := range prices {
			needed[l][m] |= needed[l-1][m]
			var h sharePruneNeed
			h.prepare(l, p)
			var flags [12]int
			active, kept := h.mark(ptr, ids, flags[:len(rows)], l)
			seen := uint16(0)
			for g, v := range flags[:len(rows)] {
				if v < 0 {
					seen |= 1 << g
				}
			}
			if needed[l][m]&^seen != 0 || seen&^repeated[l] != 0 || bits.OnesCount16(seen) != kept {
				t.Fatal("lost eligible row", rows, l, p, needed[l][m], seen, repeated[l])
			}
			if m == 0 {
				s.active += active
			}
			s.kept[m] += kept
			s.needed[m] += bits.OnesCount16(needed[l][m])
			got, n := sharePruned(ptr, ids, len(rows), l, p)
			want, ref := sharePlan(ptr, ids, len(rows), l, p)
			if ref != n || !slices.Equal(got, want) {
				t.Fatal("reference", rows, l, p, got, n, want, ref)
			}
			b := best[l][m]
			mask := 0
			for _, end := range got[:len(got)-1] {
				mask |= 1 << (end - 1)
			}
			if len(got) != b.n || got[len(got)-1] != k || mask != b.mask || int(n) != b.cost {
				t.Fatal("all partitions", rows, l, p, got, n, b)
			}
			if int(n) < p.point*len(ids) {
				s.improved[m]++
				if kept < active {
					s.mixed[m]++
				}
			}
		}
	}
	s.inputs++
}

func TestSharePruneExhaustive(t *testing.T) {
	var totals pruneTestStats
	for m := 1; m <= 3; m++ {
		for k := 1; k <= 5; k++ {
			for data := 0; data < 1<<(m*k); data++ {
				var rows [12]uint16
				for i := range rows[:4*m] {
					rows[i] = uint16((data >> ((i % m) * k)) & ((1 << k) - 1))
				}
				totals.check(t, rows[:m], k)
				totals.check(t, rows[:4*m], k)
			}
		}
	}
	for i := 0; i < 256; i++ {
		for j := i; j < 256; j++ {
			totals.check(t, []uint16{uint16(i), uint16(j)}, 8)
		}
	}
	t.Logf("%+v", totals)
	if totals.inputs != 110644 || totals.partitions != 5367980 || totals.widths != 640220 ||
		totals.active != 3219495 || totals.repeat != 1596412 ||
		totals.kept != [4]int{665833, 550004, 824722, 236403} ||
		totals.needed != [4]int{665833, 537808, 817018, 190755} {
		t.Fatal("input coverage")
	}
	for m := range 4 {
		if !(totals.needed[m] <= totals.kept[m] && totals.kept[m] < totals.repeat && totals.mixed[m] > 0) {
			t.Fatal("coverage", m)
		}
	}
}

func TestSharePruneCounterexamples(t *testing.T) {
	// 101 and 111 share two points, but only one has consecutive
	// occurrences at 0 and 2. No interval gives them the same pair.
	ptr, ids := shareTestColumns([]uint16{5, 7}, 3)
	var h sharePruneNeed
	h.prepare(3, pruneTestAdjusted(201))
	if _, kept := h.mark(ptr, ids, make([]int, 2), 3); kept != 0 {
		t.Fatal("not adjacent")
	}
	// Deleting column 2 from just the first row would create a fake
	// class of three users and five points, apparently saving four bytes.
	ptr, ids = shareTestColumns([]uint16{63, 59, 59}, 6)
	_, trueCost := sharePruned(ptr, ids, 3, 6, shareStorage())
	ptr, ids = shareTestColumns([]uint16{59, 59, 59}, 6)
	_, ghost := sharePlan(ptr, ids, 3, 6, shareStorage())
	if trueCost != 16 || ghost+1 != 14 {
		t.Fatal(trueCost, ghost)
	}
	// Already accepted rows must keep contributing to later frequencies.
	ptr, ids = shareTestColumns([]uint16{15, 15, 15, 15, 15, 15, 3, 3, 12, 12}, 4)
	h.prepare(4, shareStorage())
	if _, kept := h.mark(ptr, ids, make([]int, 10), 4); kept != 10 {
		t.Fatal("lost earlier votes", kept)
	}
	// Each pair in 1111 has four users, but they differ by pair.
	// The screen conservatively keeps the first row. No class earns
	// a discount, a fact the subsequent cardinality test can detect.
	ptr, ids = shareTestColumns([]uint16{15, 3, 3, 3, 6, 6, 6, 12, 12, 12}, 4)
	flags := make([]int, 10)
	if _, kept := h.mark(ptr, ids, flags, 4); kept != 1 || flags[0] >= 0 {
		t.Fatal("expected a false positive", kept, flags)
	}
	if _, n := sharePruned(ptr, ids, 10, 4, shareStorage()); n != 22 {
		t.Fatal("false positive changed score", n)
	}
}

func TestSharePruneRandom(t *testing.T) {
	rng := rand.New(rand.NewPCG(32181, 2047))
	prices := pruneTestPrices()
	for range 512 {
		k, m := 1+rng.IntN(16), 1+rng.IntN(32)
		rows := make([]uint16, m)
		for i := range rows {
			rows[i] = uint16(rng.IntN(1 << k))
			if i > 0 && rng.IntN(3) > 0 {
				rows[i] = rows[rng.IntN(i)]
			}
		}
		ptr, ids := shareTestColumns(rows, k)
		op, oi := slices.Clone(ptr), slices.Clone(ids)
		for _, p := range append(prices[:], pruneTestAdjusted(74+rng.IntN(128))) {
			l := 1 + rng.IntN(k+3)
			got, n := sharePruned(ptr, ids, m, l, p)
			ref, c := sharePlan(ptr, ids, m, l, p)
			if n != c || !slices.Equal(got, ref) || !slices.Equal(ptr, op) || !slices.Equal(ids, oi) {
				t.Fatal("random", rows, l, p, got, n, ref, c)
			}
		}
	}
}

func TestSharePruneWide(t *testing.T) {
	// At the maximum width, the largest legal pair distance is 255.
	for _, gap := range []int{255, 256} {
		ptr := make([]int, 258)
		var ids []int
		for j := 0; j <= 256; j++ {
			if j == 0 || j == gap {
				ids = append(ids, 0, 1, 2, 3, 4, 5, 6, 7)
			}
			ptr[j+1] = len(ids)
		}
		_, cost := sharePruned(ptr, ids, 8, 256, shareStorage())
		if gap == 255 && cost != 15 || gap == 256 && cost != 16 {
			t.Fatal("gap", gap, cost)
		}
	}
	// This artificial tariff first makes a two-member class
	// profitable at 256 points, requiring the entire 255-pair streak.
	p := sharePrice{point: 1, reference: 1, fixed: 253, minimum: 512}
	ptr, ids := make([]int, 257), make([]int, 512)
	for j := range 256 {
		ptr[j+1] = 2 * (j + 1)
		ids[2*j+1] = 1
	}
	if _, cost := sharePruned(ptr, ids, 2, 256, p); cost != 511 {
		t.Fatal("255 pairs", cost)
	}
	// Retain two rows touching the final coordinate. Remove a sparse
	// third row, and retain all empty columns and their tie effects.
	ptr, ids = make([]int, 65537), nil
	for j := range 65536 {
		if j%128 == 0 {
			ids = append(ids, 2)
		}
		if j >= 65528 {
			ids = append(ids, 1, 0)
		}
		ptr[j+1] = len(ids)
	}
	for _, price := range pruneTestPrices() {
		got, n := sharePruned(ptr, ids, 3, 256, price)
		want, c := sharePlan(ptr, ids, 3, 256, price)
		if n != c || !slices.Equal(got, want) {
			t.Fatal("max coordinate", price, n, c)
		}
	}
}

func TestSharePruneSpace(t *testing.T) {
	ptr := make([]int, 4097)
	var ids []int
	for j := range 4096 {
		if j%512 < 8 {
			ids = append(ids, 0, 1)
		}
		if j%8 == 0 {
			ids = append(ids, j/8+2)
		}
		ptr[j+1] = len(ids)
	}
	// Mixed path: group marks, reduced CSC pointers and IDs, plus
	// the four dynamic arrays of the existing planner.
	if n := testing.AllocsPerRun(3, func() { sharePruned(ptr, ids, 514, 64, shareStorage()) }); n > 7 {
		t.Fatal("allocations", n)
	}
}
