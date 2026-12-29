package productgrid

import (
	"math"
	"testing"
)

func TestExactExtremes(t *testing.T) {
	for _, z := range []struct{ a, b, w ratio }{
		{ratio{5, 21}, ratio{45, 21}, ratio{5, 7}},
		{ratio{30, 63}, ratio{30, 63}, ratio{10, 21}},
		{ratio{limit - 1, limit - 3}, ratio{limit - 1, limit - 3}, ratio{limit - 1, limit - 3}},
		{ratio{1, limit}, ratio{limit, 1}, ratio{1, 1}},
		{ratio{1, 9}, ratio{2, 9}, ratio{0, 9}},
	} {
		if got := middle(z.a, z.b); got != z.w {
			t.Fatal(z, got)
		}
	}
	for i := uint64(1); i < 300; i++ {
		for _, j := range []uint64{i, i + 1, 1<<31 + i, 1<<32 - i} {
			if exactRoot(j*j) != j || j > 1 && (exactRoot(j*j+1) != 0 || exactRoot(j*j-1) != 0) {
				t.Fatal(j)
			}
		}
	}
	if !less(limit-2, limit-1, limit-1, limit) {
		t.Fatal("wide comparison")
	}
}

func TestNormalization(t *testing.T) {
	a := []int64{-15, 48, 20, -16} // column order reversed; primitive rows 3,2
	s := normalize(a, 2)
	if s == nil || s.peak != 2 || s.rowScale[0] != 3 || s.colScale[0] != 5 || s.col[0] != 1 || s.distance(0, 1) != 2 {
		t.Fatal(s)
	}
	s = normalize([]int64{math.MinInt64, 1, 1, math.MinInt64}, 2)
	if s == nil || s.peak != limit || s.distance(0, 1) != limit {
		t.Fatal(s)
	}
	for _, bad := range [][]int64{{0, 1, 1, 2}, {1, 1, 1, 0}, {1, 1, 1, 1}, {1, 2, 3, 4}, {1, 1, 1, 3}} {
		if normalize(bad, 2) != nil {
			t.Fatal(bad)
		}
	}
}
