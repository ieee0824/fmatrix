package factorgrid

import (
	"math"
	"slices"
	"testing"
)

// Logical 4-by-6 endpoints with different numbers of copies can
// produce a physical square. A second pass needs a saved column.
func TestDegreeSignedCopies(t *testing.T) {
	row := []place{{^2, -2}, {^0, 3}, {3, -1}, {2, 4}, {^1, 1}, {0, -3}, {1, 2}}
	col := []place{{^5, 1}, {0, -1}, {1, 2}, {3, -3}, {5, 4}, {2, 1}, {4, -2}}
	count := 0
	for n := 7; n <= 8; n++ {
		if n == 8 {
			col[1].word = ^0
			col = append(col, place{0, -5})
		}
		for _, w := range [][]int64{{math.MinInt64, -1}, {5, 2}} {
			full, e := compileDegrees(4, 1, 2, w, row, col)
			if e != nil || full.WorkLen() != 18 {
				t.Fatal(e, full)
			}
			split, e := full.WithWorkLimit(17)
			if e != nil || split.WorkLen() != 17 || len(split.passes) != 2 {
				t.Fatal(e, split)
			}
			back, e := split.partition([]uint64{split.passes[1].mask, split.passes[0].mask})
			if e != nil {
				t.Fatal(e)
			}
			a := betweenReference(4, 1, 2, w, row, col)
			for _, p := range []*DegreePlan{full, split, back} {
				adds, mul, work := 15, 19, 18
				if p != full {
					adds, mul, work = 22, 33, 24
				}
				wantForward, wantReverse := adds, adds
				if n == 8 {
					wantForward += len(p.passes)
					wantReverse += len(p.passes) - 1
					mul += len(p.passes)
				}
				if p.Stats().Additions != wantForward || p.TransposeStats().Additions != wantReverse ||
					p.Stats().Multiplies != mul || p.TransposeStats().Multiplies != mul || n == 7 && p.InPlaceWorkLen() != work {
					t.Fatal(n, p.Passes(), p.Stats(), p.TransposeStats(), p.InPlaceWorkLen())
				}
				for _, tr := range []bool{false, true} {
					run, h, b := p.Mul, 7, n
					if tr {
						run, h, b = p.MulTranspose, b, h
					}
					for _, width := range []int{1, 3} {
						x, y := make([]int64, b*width), make([]int64, h*width)
						for i := range x {
							x[i] = int64(i%5) - 2
						}
						x[1] = math.MinInt64
						want := reference(a, x, 7, n, width, tr)
						temp := make([]int64, work)
						if err := run(y, x, width, temp[:p.WorkLen()]); err != nil || !slices.Equal(y, want) {
							t.Fatal(n, tr, width, err, y, want)
						}
						count++
						if n == 7 {
							if p != full && run(x, x, width, temp[:work-1]) != ErrWork {
								t.Fatal("short scratch")
							}
							if e := run(x, x, width, temp); e != nil || !slices.Equal(x, want) {
								t.Fatal(n, tr, width, e, x, want)
							}
							count++
						}
					}
				}
			}
		}
	}
	if count != 72 {
		t.Fatal(count)
	}
}
func TestDegreeWrapAndZero(t *testing.T) {
	p, err := CompileDegrees(4, 2, 2, []int64{math.MinInt64, 0, math.MinInt64})
	if err != nil || !slices.Equal(p.Passes(), []uint64{3}) {
		t.Fatal(err, p)
	}
	z, err := CompileDegrees(4, 1, 2, []int64{0, 0})
	if err != nil {
		t.Fatal(err)
	}
	a := []int64{5, 4, 3, 2, 1, 0}
	if z.Mul(a[:4], a, 1, nil) != ErrShape || z.MulTranspose(a, a[:4], 1, nil) != ErrShape || a[0] != 5 {
		t.Fatal("rectangular alias")
	}
}
