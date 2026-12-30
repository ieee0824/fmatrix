package factorgrid

import (
	"math/big"
	"math/bits"
	"slices"
	"testing"
)

// Directly enumerate the restricted words. This oracle does not use
// histories, the signed price sweep, or the range minimum trees.
func roundedTestPrice(rows [][]int64, l, k, h int) int {
	count := 0
	for i, row := range rows {
		left, right := false, false
		for j := l; j <= h; j++ {
			if row[j] != 0 {
				left = left || j < k
				right = right || j >= k
			}
		}
		if !left || !right {
			continue
		}
		repeated := false
		for _, prev := range rows[:i] {
			if slices.Equal(prev[l:h+1], row[l:h+1]) {
				repeated = true
				break
			}
		}
		if !repeated {
			count++
		}
	}
	return count
}

func roundedTestFloor(x, precision int) int {
	unit := 1
	for x/2 >= precision {
		x /= 2
		unit *= 2
	}
	return x * unit
}

func roundedTestBound(t *testing.T, d, P, Q, lower, actual int, dense bool) {
	t.Helper()
	a, b := big.NewInt(int64(actual)), big.NewInt(int64(lower))
	mul := func(p int) {
		a.Mul(a, big.NewInt(int64(p)))
		b.Mul(b, big.NewInt(int64(p)+1))
	}
	if !dense {
		mul(P)
	}
	for d > 1 {
		mul(Q)
		d /= 2
	}
	if a.Cmp(b) > 0 {
		t.Fatalf("bound violated: %s > %s", a, b)
	}
}

func roundedTestProblem(t *testing.T, d int, rows [][]int64, P, Q int) {
	t.Helper()
	var entries []mergeEntry
	pairs := make(map[[4]int64]bool)
	for i, row := range rows {
		last := -1
		for j, v := range row {
			if v == 0 {
				continue
			}
			entries = append(entries, mergeEntry{j, i, v})
			if last >= 0 {
				pairs[[4]int64{int64(last), int64(j), row[last], v}] = true
			}
			last = j
		}
	}
	slices.Reverse(entries)
	split, lower, actual := roundedIntervals(d, len(rows), entries, P, Q)
	if len(split) != d*d {
		t.Fatalf("split length %d for d=%d", len(split), d)
	}
	dense := len(entries) > 0 && len(entries) == d*len(rows)
	B, D, W := make([]int, d*d), make([]int, d*d), make([]int, d*d)
	for h := range d {
		for l := h; l < d; l++ {
			if split[l*d+h] != 0 {
				t.Fatalf("dirty diagonal or lower triangle at %d,%d", l, h)
			}
		}
		for l := h - 1; l >= 0; l-- {
			value, opt, cut, balance := maxBandInt, maxBandInt, 0, 0
			for k := l + 1; k <= h; k++ {
				x, y := l*d+k-1, k*d+h
				c := roundedTestPrice(rows, l, k, h)
				opt = min(opt, D[x]+D[y]+c)
				if split[l*d+h] == k {
					W[l*d+h] = W[x] + W[y] + c
				}
				if !dense {
					for pair := range pairs {
						i, j := int(pair[0]), int(pair[1])
						if l <= i && i < k && k <= j && j <= h {
							c--
						}
					}
					c = roundedTestFloor(c, P)
				}
				if k-l <= h+1-k {
					c += roundedTestFloor(B[x], Q) + B[y]
				} else {
					c += B[x] + roundedTestFloor(B[y], Q)
				}
				depth := min(k-l, h+1-k)
				if c < value || c == value && depth >= balance {
					value, cut, balance = c, k, depth
				}
			}
			if split[l*d+h] != cut {
				t.Fatalf("rows=%v P,Q=%d,%d [%d,%d] cut=%d want=%d", rows, P, Q, l, h, split[l*d+h], cut)
			}
			B[l*d+h] = max(value, B[(l+1)*d+h], B[l*d+h-1])
			D[l*d+h] = opt
		}
	}
	base := len(pairs)
	if dense {
		base = 0
	}
	want := max(len(pairs), base+B[d-1])
	if lower != want || actual != W[d-1] || lower > D[d-1] || actual < D[d-1] {
		t.Fatalf("rows=%v P,Q=%d,%d got %d..%d want %d..%d exact=%d", rows, P, Q, lower, actual, want, W[d-1], D[d-1])
	}
	roundedTestBound(t, d, P, Q, lower-base, actual-base, dense)
	if min(P, Q) >= len(entries) {
		old, cost := mergeIntervals(d, len(rows), entries)
		if lower != cost || actual != cost || !slices.Equal(old, split) {
			t.Fatalf("lossless precision differs from mergeIntervals: %v", rows)
		}
	}
}

func TestRoundedSubsets(t *testing.T) {
	var patterns [][]int64
	for mask := 1; mask < 16; mask++ {
		if bits.OnesCount(uint(mask)) < 2 {
			continue
		}
		row := make([]int64, 4)
		for j := range row {
			row[j] = int64(mask >> j & 1)
		}
		patterns = append(patterns, row)
	}
	for family := 0; family < 1<<len(patterns); family++ {
		var rows [][]int64
		for i, row := range patterns {
			if family>>i&1 != 0 {
				rows = append(rows, row)
			}
		}
		roundedTestProblem(t, 4, rows, 1, 1)
	}
}

func TestRoundedMixed(t *testing.T) {
	seed := uint32(12711)
	random := func(n int) int {
		seed = 1664525*seed + 1013904223
		return int(seed>>6) % n
	}
	values := []int64{1, 1, -1, 3, -1 << 63, 1<<63 - 1}
	const huge = 1 << (bits.UintSize - 2)
	for sample := 0; sample < 192; sample++ {
		d := 1 + random(13)
		rows := make([][]int64, 1+random(16))
		for i := range rows {
			row := make([]int64, d)
			for j := range row {
				if random(10) >= sample%10 {
					row[j] = values[random(len(values))]
				}
			}
			rows[i] = row
		}
		if len(rows) > 1 && sample%3 == 0 {
			rows[1] = rows[0]
		}
		for _, pq := range [][2]int{{1, 1}, {2, 4}, {huge, huge}} {
			roundedTestProblem(t, d, rows, pq[0], pq[1])
		}
	}
}

func TestRoundedGaps(t *testing.T) {
	for _, tc := range []struct {
		rows          [][]int64
		lower, actual int
	}{
		{[][]int64{{0, 1, 1, 0}, {1, 1, 1, 0}, {0, 1, 0, 1}, {1, 1, 0, 1}, {1, 1, 1, 1}}, 6, 7},
		{[][]int64{{3, 1, 1, 1, 1}, {3, 1, 1, -1, 1}, {3, 1, 1, 1, 3}}, 7, 8},
	} {
		d := len(tc.rows[0])
		roundedTestProblem(t, d, tc.rows, 1, 1)
		var entries []mergeEntry
		for i, row := range tc.rows {
			for j, v := range row {
				if v != 0 {
					entries = append(entries, mergeEntry{j, i, v})
				}
			}
		}
		_, lb, cost := roundedIntervals(d, len(tc.rows), entries, 1, 1)
		_, exact := mergeIntervals(d, len(tc.rows), entries)
		if lb != tc.lower || exact != lb || cost != tc.actual {
			t.Fatalf("got lower/exact/actual %d/%d/%d", lb, exact, cost)
		}
	}
}

func TestRoundedTagged(t *testing.T) {
	for _, tc := range []struct {
		d, r    int
		entries []mergeEntry
	}{
		{4, 3, nil},
		{1, 3, []mergeEntry{{0, 1, -1 << 63}, {0, 2, -1 << 63}}},
		{2, 2, []mergeEntry{{1, 0, 8}, {0, 1, 2}, {0, 0, 2}, {1, 1, 8}}},
		{6, 5, []mergeEntry{{0, 0, 1}, {5, 0, -3}, {0, 1, 1}, {5, 1, -3}, {0, 2, 1}, {2, 2, 1}, {5, 2, -3}, {2, 4, 1}}},
	} {
		old, id := make([]int, tc.r), make([]int, tc.r)
		for i := range id {
			id[i] = 99
		}
		_, _, last := mergeTagged(tc.d, tc.entries, old, 17)
		s, l, a, next := roundedTagged(tc.d, tc.entries, id, 17, 1, 2)
		want, lower, actual := roundedIntervals(tc.d, tc.r, tc.entries, 1, 2)
		if next != last || !slices.Equal(old, id) || !slices.Equal(s, want) || l != lower || a != actual {
			t.Fatalf("tagged mismatch: old=%v/%d new=%v/%d", old, last, id, next)
		}
	}
}

func TestRoundedFree(t *testing.T) {
	// Rows 0 and 1 are identical. Row 2 initially shares only a
	// one-symbol prefix. Extending row 2 to the same pair must
	// disable the shortcut even if it ends later than rows 0 and 1.
	e := []mergeEntry{{0, 0, 1}, {3, 0, 2}, {0, 1, 1}, {3, 1, 2}, {0, 2, 1}, {5, 2, 1}}
	if _, n, free := roundedSweep(6, 3, e, nil); !free || n != 2 {
		t.Fatalf("expected two independent pairs, got %d free=%t", n, free)
	}
	e = append(e, mergeEntry{3, 2, 2})
	if _, n, free := roundedSweep(6, 3, e, nil); free || n != 2 {
		t.Fatalf("failed to detect distinct full words, got %d free=%t", n, free)
	}
}

func TestRoundedLimits(t *testing.T) {
	for _, v := range [][5]int{
		{0, 1, 0, 1, 1}, {1, -1, 0, 1, 1}, {1, 1, -1, 1, 1},
		{2, 1, 3, 1, 1}, {2, 1, 0, 3, 1}, {2, 1, 0, 1, 0},
		{2, 1, 0, 1, -1}, {linearMax, 1, 0, 1, 1}, {maxBandInt, maxBandInt, 0, 1, 1},
	} {
		if roundedFits(v[0], v[1], v[2], v[3], v[4]) {
			t.Fatalf("accepted %v", v)
		}
	}
	if !roundedFits(1, 0, 0, 1, 1) || !roundedFits(4096, linearMax, linearMax, 1, 2) {
		t.Fatal("rejected a representable shape")
	}
	if split, _, _ := roundedIntervals(1, 0, nil, 1, 3); split != nil {
		t.Fatal("invalid precision")
	}
	id := []int{42}
	if split, _, _, last := roundedTagged(1, []mergeEntry{{0, 0, 1}}, id, maxBandInt, 1, 1); split != nil || last != maxBandInt || id[0] != 42 {
		t.Fatal("symbol overflow or mutation on failure")
	}
}
