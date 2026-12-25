//go:build armprobe || chainbench

package blockdot

import (
	"math/bits"
	"math/rand/v2"
	"slices"
	"testing"
)

func TestShareSearchThreshold(t *testing.T) {
	lowest, equality, minimum := 1<<30, 0, 0
	for n := 1; n <= 256; n++ {
		for f := 1; f <= 512; f++ {
			raw, shared := f*n, f+n+5
			if (shared < raw) != ((f-1)*(n-1) > 6) {
				t.Fatal(f, n)
			}
			// A partial list of references plus a raw remainder
			// cannot beat the better of the two extreme choices.
			for h := 1; h < f; h++ {
				if h+n+5+(f-h)*n < min(raw, shared) {
					t.Fatal("partial sharing", f, n, h)
				}
			}
			if shared == raw {
				equality++
			}
			if shared < raw {
				lowest = min(lowest, raw)
				if raw == 15 {
					minimum++
					if f != 3 && f != 5 {
						t.Fatal("unexpected minimum", f, n)
					}
				}
			}
			prev := (f-1)*n - min((f-1)*n, f-1+n+5)
			if shareMarginal(f, uint16(n)) != raw-min(raw, shared)-prev {
				t.Fatal("marginal", f, n)
			}
		}
	}
	if lowest != 15 || minimum != 2 || equality != 4 {
		t.Fatal(lowest, minimum, equality)
	}
}

// The low bit of a test row is column zero. Rotate and reverse the
// per-column order, including when several virtual rows are identical.
func shareTestColumns(rows []uint16, k int) ([]int, []int) {
	ptr := make([]int, k+1)
	var ids []int
	for j := range k {
		for i := range rows {
			r := (len(rows) + j - i - 1) % len(rows)
			if rows[r]>>j&1 != 0 {
				ids = append(ids, r)
			}
		}
		ptr[j+1] = len(ids)
	}
	return ptr, ids
}

// Try both representations of every distinct support, including ties.
// The exhaustive tests below have at most 12 rows and 10 columns.
func shareTestAssignments(raw, dict []int, n int) int {
	if n == 0 {
		return 0
	}
	n--
	return min(raw[n]+shareTestAssignments(raw, dict, n), dict[n]+shareTestAssignments(raw, dict, n))
}

func shareTestScore(rows []uint16, first, end int) int {
	return shareTestPrice(rows, first, end, Share256)
}

// Count the path through the two-at-a-time build loop directly.
func shareTestBuild(t int) int {
	if t < 2 {
		return 0
	}
	steps := 11 + 3
	left := t - 2
	if left > 0 {
		steps += 2
		if left >= 2 {
			for left >= 2 {
				steps += 10
				left -= 2
			}
			steps += 2
		}
		steps += left * 4
	}
	return steps
}

func testShareRates(rule ShareRule) (int, int) {
	switch rule {
	case Share256:
		return 1, 1
	case ShareTraffic:
		return 3, 5
	case ShareBalanced, ShareGuarded:
		return 13, 17
	case ShareA32:
		return 73, 144
	default:
		panic("unexpected rule")
	}
}

func shareTestPrice(rows []uint16, first, end int, rule ShareRule) int {
	point, reference := testShareRates(rule)
	var sets [12]uint16
	var raw, dict [12]int
	n := 0
	for _, row := range rows {
		v := (row >> first) & ((1 << (end - first)) - 1)
		if v == 0 {
			continue
		}
		id := slices.Index(sets[:n], v)
		if id < 0 {
			id = n
			sets[n] = v
			terms := bits.OnesCount16(v)
			dict[n] = 5 + point*terms
			switch rule {
			case ShareBalanced, ShareGuarded:
				dict[n] = 45 + 13*terms
			case ShareA32:
				dict[n] = 16 * shareTestBuild(terms)
			}
			n++
		}
		raw[id] += point * bits.OnesCount16(v)
		dict[id] += reference
	}
	if rule == ShareGuarded {
		for i := range n {
			u := bits.OnesCount16(sets[i])
			f := raw[i] / (13 * u)
			if f+u+5 > f*u || 5*f+3*u+5 > 3*f*u {
				dict[i] = raw[i]
			}
		}
	}
	return shareTestAssignments(raw[:], dict[:], n)
}

// Exhaust all subsets of internal boundaries. For an equal number of
// cuts the smaller mask prefers the longer block at the last difference:
// its highest differing bit is zero. No prefix DP is used here.
func checkShareSearch(t *testing.T, rows []uint16, k int) int {
	return checkSharePrice(t, rows, k, Share256)
}
func checkSharePrice(t *testing.T, rows []uint16, k int, rule ShareRule) int {
	point, _ := testShareRates(rule)
	t.Helper()
	var score [11][11]int
	for i := range k {
		for j := i + 1; j <= k; j++ {
			score[i][j] = shareTestPrice(rows, i, j, rule)
		}
	}
	var best [11]struct{ value, pieces, mask int }
	for mask := 0; mask < 1<<(k-1); mask++ {
		value, longest, first := 0, 0, 0
		pieces := 1 + bits.OnesCount(uint(mask))
		for j := 1; j <= k; j++ {
			if j < k && mask>>(j-1)&1 == 0 {
				continue
			}
			value += score[first][j]
			longest = max(longest, j-first)
			first = j
		}
		for l := longest; l <= k; l++ {
			b := &best[l]
			if b.pieces == 0 || value < b.value || value == b.value && pieces < b.pieces {
				b.value, b.pieces, b.mask = value, pieces, mask
			}
		}
	}
	ptr, ids := shareTestColumns(rows, k)
	strict := 0
	for l := 1; l <= k; l++ {
		want := best[l]
		price := rule.price()
		got, n := sharePlan(ptr, ids, len(rows), l, price)
		if rule == ShareGuarded {
			sparse, total := shareLattice(ptr, ids, len(rows), l, price)
			if n != total || !slices.Equal(got, sparse) {
				t.Fatal("guard lattice changed answer", rows, k, l, got, n, sparse, total)
			}
			pruned, score := sharePruned(ptr, ids, len(rows), l, price)
			if n != score || !slices.Equal(got, pruned) {
				t.Fatal("screening changed answer", rows, k, l, got, n, pruned, score)
			}
		}
		if len(got) != want.pieces || got[len(got)-1] != k || n != int64(want.value) {
			t.Fatal(rows, k, l, got, n, want)
		}
		last, mask := 0, 0
		for _, end := range got {
			if end <= last || end-last > l {
				t.Fatal("invalid ends", got, l)
			}
			if end < k {
				mask |= 1 << (end - 1)
			}
			last = end
		}
		if mask != want.mask {
			t.Fatal("boundary order", rows, k, l, mask, want)
		}
		if want.value < point*len(ids) {
			strict++
		}
	}
	return strict
}

func TestShareSearchExhaustive(t *testing.T) {
	// Row permutations preserve the objective. Enumerate all multisets
	// of binary rows in the six shapes, without merging equal rows.
	inputs, partitions, searches, strict, fewerBytes := 0, 0, 0, 0, 0
	blend, steps := 0, 0
	for _, shape := range [][2]int{{2, 8}, {3, 6}, {4, 5}, {5, 4}, {8, 3}, {12, 3}} {
		m, k := shape[0], shape[1]
		rows := make([]uint16, m)
		var visit func(int, uint16)
		visit = func(i int, lower uint16) {
			if i == m {
				strict += checkShareSearch(t, rows, k)
				fewerBytes += checkSharePrice(t, rows, k, ShareTraffic)
				blend += checkSharePrice(t, rows, k, ShareBalanced)
				steps += checkSharePrice(t, rows, k, ShareA32)
				inputs++
				partitions += 1 << (k - 1)
				searches += k
				return
			}
			for v := lower; v < 1<<k; v++ {
				rows[i] = v
				visit(i+1, v)
			}
		}
		visit(0, 0)
	}
	t.Log(inputs, partitions, searches, strict, fewerBytes, blend, steps)
	if inputs != 203343 || partitions != 6864092 || searches != 1032013 || strict != 9685 || fewerBytes != 8350 || blend != 13746 || steps != 3673 {
		t.Fatal("coverage")
	}
}

func TestShareSearchRandom(t *testing.T) {
	rng := rand.New(rand.NewPCG(4935, 1682))
	for trial := range 512 {
		k := 1 + rng.IntN(10)
		rows := make([]uint16, 1+rng.IntN(12))
		for i := range rows {
			rows[i] = uint16(rng.IntN(1 << k))
			if i > 0 && rng.IntN(4) < trial%4 {
				rows[i] = rows[rng.IntN(i)]
			}
		}
		checkShareSearch(t, rows, k)
		checkSharePrice(t, rows, k, ShareTraffic)
		checkSharePrice(t, rows, k, ShareBalanced)
		checkSharePrice(t, rows, k, ShareA32)
	}
}

func TestShareSearchJointCuts(t *testing.T) {
	rows := []uint16{6, 14, 7, 15, 6, 14, 7, 15}
	ptr, ids := shareTestColumns(rows, 4)
	if c := shareTestScore(rows, 0, 4); c != 24 {
		t.Fatal("no cut", c)
	}
	for j := 1; j < 4; j++ {
		if c := shareTestScore(rows, 0, j) + shareTestScore(rows, j, 4); c != 24 {
			t.Fatal("one cut", j, c)
		}
	}
	legacy, old := cutSearch(ptr, ids, len(rows), 4)
	ends, n := shareSearch(ptr, ids, len(rows), 4)
	if !slices.Equal(legacy, []int{1, 4}) || old != 33 ||
		!slices.Equal(ends, []int{1, 3, 4}) || n != 23 {
		t.Fatal(legacy, old, ends, n)
	}
}

func TestShareSearchBounds(t *testing.T) {
	if got, n := shareSearch([]int{0}, nil, 0, 256); len(got) != 0 || n != 0 {
		t.Fatal(got, n)
	}
	for _, k := range []int{256, 513, 65536} {
		ptr := make([]int, k+1)
		var ids []int
		for j := range k {
			if k != 65536 || j >= k-8 {
				ids = append(ids, 0, 1)
			}
			ptr[j+1] = len(ids)
		}
		ptrCopy, idsCopy := slices.Clone(ptr), slices.Clone(ids)
		got, n := shareSearch(ptr, ids, 2, 256)
		want := map[int]int64{256: 263, 513: 528, 65536: 15}[k]
		if n != want || len(got) != (k+255)/256 || !slices.Equal(ptr, ptrCopy) || !slices.Equal(ids, idsCopy) {
			t.Fatal("cost or modification", k, n, got)
		}
		for i, v := range got {
			if v != k-256*(len(got)-i-1) {
				t.Fatal(k, got)
			}
		}
	}
}

func TestShareSearchTraffic(t *testing.T) {
	p := shareAccess()
	least := 1 << 30
	for width := 1; width <= 256; width++ {
		prior := 0
		for uses := 1; uses <= 512; uses++ {
			gain := max(0, 3*uses*width-(3*width+5+5*uses))
			if p.marginal(uses, width) != gain-prior {
				t.Fatal(uses, width, gain)
			}
			if gain > 0 {
				least = min(least, uses*width)
			}
			prior = gain
		}
	}
	if least != p.minimum {
		t.Fatal("minimum number of terms", least)
	}
	// Repeating two positions eight times saves storage but
	// increases traffic, whereas two uses of six positions do the reverse.
	for _, c := range [][4]int{{8, 2, 1, 0}, {2, 6, 0, 1}} {
		a := make([]int8, c[0]*c[1])
		for i := range a {
			a[i] = 1
		}
		for j, r := range []ShareRule{Share256, ShareTraffic} {
			p := TryShare4(a, c[0], c[1], r)
			if p == nil || len(p.table.size) != c[2+j] {
				t.Fatal("different objectives", c, r)
			}
		}
	}
}

func TestShareSearchSpace(t *testing.T) {
	ptr := make([]int, 4097)
	ids := make([]int, 2*(len(ptr)-1))
	for j := range len(ptr) - 1 {
		ids[2*j], ids[2*j+1] = j/64, 100+j/64
		ptr[j+1] = 2 * (j + 1)
	}
	if n := testing.AllocsPerRun(3, func() { shareSearch(ptr, ids, 1024, 64) }); n > 4 {
		t.Fatal("allocations", n)
	}
}
