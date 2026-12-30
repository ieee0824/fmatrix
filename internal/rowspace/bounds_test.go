package rowspace

import (
	"math"
	"math/bits"
	"testing"
)

func TestClass(t *testing.T) {
	for _, tt := range []struct {
		n, r, h, b, u int
		cols          []Column
		want          Guarantee
	}{
		{2, 1, 0, 0, 0, []Column{{}, {}}, CompleteRows},
		{2, 1, 0, 0, 0, []Column{{0, 1}, {}}, None},
		{4, 2, 0, 0, 8, []Column{{0, 1}, {0, 1}, {0, 1}}, Parity},
		{5, 2, 0, 0, 0, []Column{{0, 1}, {0, 1}, {0, 1}}, None},
		{5, 2, 0, 0, 0, []Column{{0, 1}, {}, {0, 1}}, Repetitions},
		{5, 2, 0, 0, 1, []Column{{0, 1}, {}, {0, 1}}, None},
		{4, 2, 0, 0, 0, []Column{{1, 0}, {}, {}}, None},
		{8, 3, 0, 0, 0, []Column{{1, 1}, {0, 1}, {0, 1}, {0, 1}}, Parity},
		{9, 3, 0, 0, 0, []Column{{1, 1}, {0, 1}, {}, {}}, Repetitions},
		{8, 3, 0, 0, 0, []Column{{1, 1}, {0, 1}, {1, 0}, {}}, None},
		{7, 3, 1, 0, 100, []Column{{0, 1}, {0, 1}, {}, {}}, CompleteRows},
		{8, 3, 1, 0, 100, []Column{{0, 1}, {0, 1}, {}, {}}, None},
		{9, 3, 0, 1, 0, []Column{{0, 1}, {0, 1}, {}, {}}, None},
		{8, 3, 0, 0, 0, []Column{{math.MaxInt, math.MaxInt}, {}, {}, {}}, None},
		{math.MaxInt, 3, 0, math.MaxInt, math.MaxInt, make([]Column, 4), None},
	} {
		b := Bounds{tt.r, tt.h, tt.b, tt.u, tt.cols}
		if got, err := b.Class(tt.n); err != nil || got != tt.want {
			t.Errorf("n=%d %+v got %d,%v want %d", tt.n, b, got, err, tt.want)
		}
	}
	cols := make([]Column, 9)
	for j := range cols {
		cols[j].Flips = 4
	}
	for _, tt := range []struct {
		n, b, u int
		want    Guarantee
	}{{244, 18, 8, None}, {256, 17, 9, CompleteRows}} {
		got, err := (Bounds{8, 20, tt.b, tt.u, cols}).Class(tt.n)
		if err != nil || got != tt.want {
			t.Fatal(tt, got, err)
		}
	}
}

func TestInvalidBounds(t *testing.T) {
	c := make([]Column, 3)
	for _, b := range []Bounds{
		{0, 0, 0, 0, c}, {3, 0, 0, 0, c}, {bits.UintSize - 2, 0, 0, 0, make([]Column, bits.UintSize)},
		{2, -1, 0, 0, c}, {2, 5, 0, 0, c}, {2, 0, -1, 0, c}, {2, 0, 0, -1, c},
		{2, 0, 0, 0, []Column{{math.MaxInt, 0}, {}, {0, -1}}},
		{2, 0, 0, 0, []Column{{-1, 0}, {}, {}}},
	} {
		if _, err := b.Class(8); err != ErrInput {
			t.Fatal(b, err)
		}
	}
	for _, n := range []int{-1, 0, 3} {
		if _, err := (Bounds{Rank: 2, Columns: c}).Class(n); err != ErrInput {
			t.Fatal(n, err)
		}
	}
}
