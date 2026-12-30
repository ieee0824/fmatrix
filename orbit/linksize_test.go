package orbit

import (
	"math/rand/v2"
	"slices"
	"testing"
)

// Count exact hits and total Arithmetic gap, with the link count
// prescribed (first two entries) or chosen optimally (last two).
type sizeScore [4]int

func sizeCompare(t *testing.T, score *sizeScore, lower, opt []int) {
	t.Helper()
	for k, x := range lower {
		if x > opt[k] || x < k || (x-k)%2 != 0 {
			t.Fatalf("k=%d, lower=%v, optimum=%v", k, lower, opt)
		}
		if x == opt[k] {
			score[0]++
		}
		score[1] += opt[k] - x
	}
	gap := slices.Min(opt) - slices.Min(lower)
	if gap == 0 {
		score[2]++
	}
	score[3] += gap
}

// Compare successive relaxations on the SAME physical rows. For the
// extra zero-row reduction use the public entry point. boundOracle
// enumerates all partitions and every labeled tree by Prüfer codes.
func sizeMeasure(t *testing.T, a []int64, m int, no bool, score *[4]sizeScore) {
	t.Helper()
	const n = 3
	opt := boundOracle(a, m, n, no)
	w, err := prepare(a, m, n, nil, 0, Options{Search: Exact, NoSigns: no})
	if err != nil {
		t.Fatal(err)
	}
	s := sizeMatrix{w, make([]int, m)}
	for i := range m {
		s.active[i] = i
	}
	raw := s.profile(true)
	full, err := SizeBounds(a, m, n, no)
	if err != nil {
		t.Fatal(err)
	}
	var data [4][n]int
	for k, p := range raw {
		data[0][k], data[1][k], data[2][k] = p.Basic, p.RootLower, p.Lower
		data[3][k] = full[k].Lower
	}
	for j := range data {
		sizeCompare(t, &score[j], data[j][:], opt)
	}
}

func TestSizeBoundsBinary(t *testing.T) {
	// All row multisets, with the leftmost entry as the low bit.
	for _, tc := range []struct {
		m    int
		no   bool
		want [4]sizeScore
	}{
		{4, false, [4]sizeScore{{984, 12, 324, 6}, {990, 0, 330, 0}, {990, 0, 330, 0}, {990, 0, 330, 0}}},
		{4, true, [4]sizeScore{{981, 18, 327, 3}, {984, 12, 330, 0}, {990, 0, 330, 0}, {990, 0, 330, 0}}},
		{5, false, [4]sizeScore{{2106, 544, 649, 179}, {2125, 502, 656, 169}, {2129, 494, 658, 165}, {2235, 282, 721, 87}}},
	} {
		if testing.Short() && tc.m > 4 {
			continue
		}
		var score [4]sizeScore
		a := make([]int64, 3*tc.m)
		var visit func(int, int)
		visit = func(row, first int) {
			if row == tc.m {
				sizeMeasure(t, a, tc.m, tc.no, &score)
				return
			}
			for v := first; v < 8; v++ {
				for col := range 3 {
					a[3*row+col] = int64((v >> col) & 1)
				}
				visit(row+1, v)
			}
		}
		visit(0, 0)
		if score != tc.want {
			t.Fatalf("m=%d noSigns=%t got %v want %v", tc.m, tc.no, score, tc.want)
		}
		t.Log(tc.m, tc.no, score)
	}
}

func TestSizeBoundsTernary(t *testing.T) {
	if testing.Short() {
		t.Skip("all partitions and trees for 256 matrices")
	}
	state := uint32(98765)
	a := make([]int64, 15)
	var got [4]sizeScore
	for range 256 {
		for i := range a {
			state = state*1664525 + 1013904223
			a[i] = int64((state>>6)%3) - 1
		}
		sizeMeasure(t, a, 5, false, &got)
	}
	want := [4]sizeScore{{412, 760, 99, 230}, {426, 730, 105, 222}, {437, 708, 110, 214}, {472, 632, 128, 194}}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v want %v", got, want)
		}
	}
	t.Log(got)
}

func TestSizeBoundsWitnesses(t *testing.T) {
	for _, tc := range []struct {
		rows []int
		no   bool
		k    int
		want SizeBound
		opt  int
	}{
		// The three requests all use the last row.
		{[]int{1, 2, 4, 7}, false, 1, SizeBound{9, 11, 11}, 11},
		// The cheapest forest plus compatible root prices closes the gap.
		{[]int{3, 3, 5, 6}, false, 1, SizeBound{9, 11, 11}, 11},
		// One root is not enough to expose a nonroot conflict.
		{[]int{1, 2, 3, 5}, true, 2, SizeBound{10, 10, 12}, 12},
		// Counterexample with five nonzero rows, including a duplicate.
		{[]int{1, 1, 2, 4, 7}, false, 1, SizeBound{9, 9, 9}, 11},
	} {
		a := make([]int64, 3*len(tc.rows))
		for i, word := range tc.rows {
			for j := range 3 {
				a[3*i+j] = int64((word >> j) & 1)
			}
		}
		got, err := SizeBounds(a, len(tc.rows), 3, tc.no)
		opt := boundOracle(a, len(tc.rows), 3, tc.no)
		if err != nil || got[tc.k] != tc.want || opt[tc.k] != tc.opt {
			t.Fatal(tc, got, opt, err)
		}
	}
}

func TestSizeBoundsWords(t *testing.T) {
	r := rand.New(rand.NewPCG(174, 271))
	for trial := range 144 {
		m, n := 1+r.IntN(5), 1+r.IntN(4)
		a := make([]int64, m*n)
		for i := range a {
			a[i] = randomWord(r)
		}
		switch trial % 4 {
		case 0:
			clear(a)
		case 1:
			copy(a[n:], a[:n])
		case 2:
			clear(a[:n])
		case 3:
			a[0] = -1 << 63
		}
		before := slices.Clone(a)
		active := 0
		for i := range m {
			if rowCount(a[i*n:(i+1)*n], nil) > 0 {
				active++
			}
		}
		for _, no := range []bool{false, true} {
			want := boundOracle(a, m, n, no)
			full, err := SizeBounds(a, m, n, no)
			if err != nil || len(full) != n {
				t.Fatal(err, len(full))
			}
			lite, err := SizeBoundsLite(a, m, n, no)
			if err != nil || len(lite) != n || !slices.Equal(a, before) {
				t.Fatal(err, len(lite), a, before)
			}
			for k, p := range full {
				if p.Basic > p.RootLower || p.RootLower > p.Lower || p.Lower > want[k] ||
					(active <= 4 && p.Lower != want[k]) ||
					lite[k] != (SizeBound{p.Basic, p.RootLower, p.RootLower}) {
					t.Fatal(trial, no, k, p, lite[k], want, a)
				}
			}
		}
	}
	for _, f := range []func([]int64, int, int, bool) ([]SizeBound, error){SizeBounds, SizeBoundsLite} {
		for _, shape := range [][2]int{{0, 3}, {3, 0}, {1, 2}, {-1, 2}, {maxElements, 2}} {
			if got, err := f(nil, shape[0], shape[1], false); err != ErrShape || got != nil {
				t.Fatal(shape, got, err)
			}
		}
	}
}
