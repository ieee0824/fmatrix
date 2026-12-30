package factorgrid

import (
	"math/bits"
	"slices"
	"testing"
)

// Count maximal contained subtrees directly. A leaf interval starts with
// one component per position and loses one per contained internal node.
func transposeBoundRangeCost(d int, nodes [][2]int) int {
	worst := 0
	for lo := 0; lo < d; lo++ {
		for hi := lo + 1; hi <= d; hi++ {
			pieces := hi - lo
			for _, v := range nodes {
				if lo <= v[0] && v[1] <= hi {
					pieces--
				}
			}
			worst = max(worst, pieces)
		}
	}
	return worst
}

// Exhaust all bracketings without using the binomial capacity or the
// prefix/suffix recurrences under test.
func transposeBoundEnumerate(lo, hi int) [][][2]int {
	if hi == lo+1 {
		return [][][2]int{nil}
	}
	var out [][][2]int
	for mid := lo + 1; mid < hi; mid++ {
		left := transposeBoundEnumerate(lo, mid)
		right := transposeBoundEnumerate(mid, hi)
		for _, a := range left {
			for _, b := range right {
				v := append([][2]int{{lo, hi}}, a...)
				out = append(out, append(v, b...))
			}
		}
	}
	return out
}

func TestMergeTransposeBoundShape(t *testing.T) {
	for d := 2; d <= 64; d++ {
		depth, z := mergeTransposeShape(d)
		var nodes [][2]int
		var walk func(int, int, int)
		walk = func(l, r, h int) {
			if r-l == 1 {
				return
			}
			k := l + 1
			for i := k + 1; i < r; i++ {
				if depth[i] > depth[k] {
					k = i
				}
			}
			if depth[k] != -h {
				t.Fatalf("d=%d interval [%d,%d) depth=%d want %d", d, l, r, depth[k], -h)
			}
			nodes = append(nodes, [2]int{l, r})
			walk(l, k, h+1)
			walk(k, r, h+1)
		}
		walk(0, d, 0)
		got := transposeBoundRangeCost(d, nodes)
		if got != z.Cover || z.Height != 1-slices.Min(depth) || z.Height > got+bits.Len(uint(got-1)) {
			t.Fatalf("d=%d stats=%+v cover=%d depth=%v", d, z, got, depth)
		}
		if d <= 9 {
			best := d
			for _, tree := range transposeBoundEnumerate(0, d) {
				best = min(best, transposeBoundRangeCost(d, tree))
			}
			if got != best {
				t.Fatalf("d=%d cover=%d optimum=%d", d, got, best)
			}
		}
	}
}

func TestMergeTransposeBoundIntervals(t *testing.T) {
	// A full row and an interval have reverse optimum 1.
	for d := 2; d <= 12; d++ {
		worst := 0
		for lo := 0; lo < d; lo++ {
			for hi := lo + 1; hi <= d; hi++ {
				var a []MergeTerm
				for j := 0; j < d; j++ {
					a = append(a, MergeTerm{0, j, 1})
					if lo <= j && j < hi {
						a = append(a, MergeTerm{1, j, 1})
					}
				}
				p, z, err := CompileMergeTransposeBound(a, 2, d, MergeSearchOptions{})
				if err != nil {
					t.Fatal(err)
				}
				got := p.TransposeStats().Additions
				if z.Active != d || got != p.Stats().Additions+2-d || got > z.Cover {
					t.Fatalf("d=%d [%d,%d) stats=%+v got=%d", d, lo, hi, z, got)
				}
				worst = max(worst, got)
				if d == 8 && lo == 1 && hi == 7 {
					b, err := CompileMergeSparse(a, 2, d, MergeOptions{Mode: MergeBalanced})
					if err != nil || got != 3 || b.Stats().Additions != 10 || b.TransposeStats().Additions != 4 {
						t.Fatalf("balanced witness: %v", err)
					}
				}
			}
		}
		if worst != bits.Len(uint(d+1))-1 {
			t.Fatalf("d=%d reverse factor=%d", d, worst)
		}
	}
}

func TestMergeTransposeBoundProducts(t *testing.T) {
	const m, n, w = 5, 4, 2
	sample := []MergeTerm{
		{3, 1, -5}, {0, 3, 1 << 62}, {1, 2, -3},
		{0, 1, -5}, {3, 3, 1 << 62}, {4, 0, 1},
	}
	for _, a := range [][]MergeTerm{nil, {{0, 1, 3}, {2, 1, 3}}, sample} {
		for _, rows := range []bool{false, true} {
			p, z, err := CompileMergeTransposeBound(a, m, n, MergeSearchOptions{ByRows: rows})
			if err != nil {
				t.Fatal(err)
			}
			if (len(a) == 0 || len(a) == 2 && !rows) && (z.Active != 0 || z.Height != 0 || z.Cover != 1) {
				t.Fatalf("unexpected empty core: %+v", z)
			}
			for _, tr := range []bool{false, true} {
				in, out := n, m
				mul := p.Mul
				if tr {
					in, out, mul = m, n, p.MulTranspose
				}
				x, y := make([]int64, in*w), make([]int64, out*w)
				want := make([]int64, len(y))
				for i := range x {
					x[i] = int64(3*i - 7)
				}
				for _, e := range a {
					r, c := e.Row, e.Col
					if tr {
						r, c = c, r
					}
					for j := 0; j < w; j++ {
						want[w*r+j] += e.Value * x[w*c+j]
					}
				}
				if err := mul(y, x, w, make([]int64, p.WorkLen())); err != nil || !slices.Equal(y, want) {
					t.Fatalf("rows=%t tr=%t got=%v want=%v err=%v", rows, tr, y, want, err)
				}
			}
		}
	}
	if _, _, err := CompileMergeTransposeBound(sample, m, n, MergeSearchOptions{Checks: m + n + 5}); err != ErrMergeLimit {
		t.Fatalf("short budget: %v", err)
	}
	if _, _, err := CompileMergeTransposeBound([]MergeTerm{{0, 0, 1}, {0, 0, 1}}, 1, 1, MergeSearchOptions{}); err != ErrShape {
		t.Fatalf("duplicate: %v", err)
	}
}
