package factorgrid

import (
	"slices"
	"testing"
)

func TestVisitCube(t *testing.T) {
	for _, s := range [][3]int{{4, 2, 1}, {9, 4, 3}, {16, 6, 4}, {15, 7, 6}} {
		p, err := CompileProfileCube(s[0], s[1], s[2])
		if err != nil {
			t.Fatal(err)
		}
		m := p.Order()
		x, y := make([]int64, m), make([]int64, p.Rows())
		w := make([]int64, p.RowWorkLen())
		for i := range x {
			x[i] = int64(i*i - 1723)
		}
		if p.Mul(y, x, 1, w) != nil {
			t.Fatal(s)
		}
		count := 0
		cb := func(i int, row []int64) {
			if i != count || len(row) != p.Profiles() {
				t.Fatal(i, count)
			}
			for j, v := range row {
				if v != y[m*j+i] {
					t.Fatal(s, i, j)
				}
			}
			// The visitor is free to write all of the borrowed slice.
			clear(row)
			count++
		}
		old := slices.Clone(x)
		if p.Visit(x, w, cb) != nil || count != m || !slices.Equal(old, x) {
			t.Fatal(s, count)
		}
		if p.Visit(x, w[1:], cb) != ErrWork || p.Visit(x, w, nil) != ErrShape {
			t.Fatal(s)
		}
		if n := testing.AllocsPerRun(2, func() {
			count = 0
			if p.Visit(x, w, cb) != nil {
				panic("shape")
			}
		}); n != 0 {
			t.Fatal(n)
		}
	}
}
