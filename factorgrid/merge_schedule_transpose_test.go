package factorgrid

import (
	"slices"
	"testing"
)

// Only the physical tree is visible here. The cost of an interval is
// its length minus one per contained internal node.
func coverPieces(a [][2]int, r [2]int) int {
	n := r[1] - r[0]
	for _, v := range a {
		if r[0] <= v[0] && v[1] <= r[1] {
			n--
		}
	}
	return n
}

func coverSchedules(d int, visit func([]int)) {
	var path []int
	var walk func(int)
	walk = func(m int) {
		if m == 1 {
			visit(path)
			return
		}
		for b := 2; b <= m; b++ {
			path = append(path, b)
			walk(1 + (m-1)/b)
			path = path[:len(path)-1]
		}
	}
	walk(d)
}

func TestMergeScheduleTransposeRatio(t *testing.T) {
	checks, queries, plans := 0, 0, 0
	for d := 2; d <= 9; d++ {
		all := transposeBoundEnumerate(0, d)
		coverSchedules(d, func(widths []int) {
			plans++
			var fixed [][2]int
			span := 1
			for _, w := range widths {
				span *= w
				for l := 0; l+1 < d; l += span {
					fixed = append(fixed, [2]int{l, min(d, l+span)})
				}
			}
			// Enumerate all refinements. Determine their best cover for
			// each interval separately.
			var options [][][2]int
			for _, x := range all {
				ok := true
				for _, v := range fixed {
					if !slices.Contains(x, v) {
						ok = false
						break
					}
				}
				if ok {
					options = append(options, x)
				}
			}
			if len(options) == 0 {
				t.Fatal("empty", d, widths)
			}
			var best [10][10]int
			worst := 0
			for i := range d {
				for j := i + 1; j <= d; j++ {
					terms := make([]MergeTerm, 0, 2*d)
					for h := 0; h < d; h++ {
						terms = append(terms, MergeTerm{0, h, 1})
						if h >= i && h < j {
							terms = append(terms, MergeTerm{1, h, 1})
						}
					}
					u := d + 1
					for _, a := range options {
						u = min(u, coverPieces(a, [2]int{i, j}))
					}
					best[i][j] = u
					worst = max(worst, u)
					p, _, e := CompileMergeSchedule(terms, 2, d, widths, MergeScheduleOptions{})
					if e != nil || p.TransposeStats().Additions != u {
						t.Fatal(d, widths, i, j, u, e)
					}
					queries++
				}
			}
			if got, e := MergeScheduleTransposeRatio(d, widths); e != nil || got != worst {
				t.Fatal(d, widths, got, e, worst)
			}
			// Each comparison tree admits a single refinement realizing
			// all of its interval minima at once.
			for _, source := range all {
				found := false
				for _, candidate := range options {
					ok := true
					for _, x := range source {
						if coverPieces(candidate, x) != best[x[0]][x[1]] {
							ok = false
							break
						}
					}
					if ok {
						found = true
						break
					}
				}
				if !found {
					t.Fatal("no simultaneous refinement", d, widths, source)
				}
				checks++
			}
		})
	}
	if checks != 25840 || queries != 1488 || plans != 50 {
		t.Fatal(checks, queries, plans)
	}
}

func TestMergeScheduleTransposeShape(t *testing.T) {
	for _, u := range []struct {
		d    int
		w    []int
		want int
	}{
		{0, nil, 1}, {1, nil, 1}, {2, []int{maxBandInt}, 1},
		{6, []int{2, 3}, 3}, {8, []int{2, 2, 2}, 4}, {9, []int{3, 3}, 3},
		{12, []int{2, 2, 3}, 5}, {64, []int{4, 4, 4}, 5},
	} {
		if got, e := MergeScheduleTransposeRatio(u.d, u.w); e != nil || got != u.want {
			t.Fatal(u, got, e)
		}
	}
	for _, u := range []struct {
		d int
		w []int
	}{
		{-1, nil}, {0, []int{3}}, {9, nil}, {9, []int{3}}, {9, []int{3, 1, 3}}, {9, []int{3, 3, 2}}, {linearMax + 1, nil},
	} {
		if _, e := MergeScheduleTransposeRatio(u.d, u.w); e != ErrShape {
			t.Fatal(u, e)
		}
	}
	if a := testing.AllocsPerRun(100, func() {
		v, e := MergeScheduleTransposeRatio(1000000, []int{4, 3, 4, 5, 8, 16, 33})
		if e != nil || v != 13 {
			panic("cover")
		}
	}); a != 0 {
		t.Fatal("extra allocations", a)
	}
}
