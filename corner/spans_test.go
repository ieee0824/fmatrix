package corner

import (
	"math"
	"slices"
	"testing"
)

// Count by testing every partner independently, with no sorted
// lookup or cumulative sums.
func interior(x, y []Entry, flip bool) uint64 {
	var c uint64
	type bounds struct{ lo, hi int32 }
	spans := map[int32]bounds{}
	for _, e := range x {
		i, t := e.Row, e.Col
		if flip {
			i, t = t, i
		}
		b, ok := spans[i]
		if !ok {
			b = bounds{t, t}
		}
		spans[i] = bounds{min(b.lo, t), max(b.hi, t)}
	}
	for _, b := range spans {
		for _, f := range y {
			v := f.Row
			if flip {
				v = f.Col
			}
			if b.lo < v && v < b.hi {
				c++
			}
		}
	}
	return c
}

func verifySpans(t *testing.T, a, b *Matrix, m, k, n int, want []int64) {
	t.Helper()
	u, v := interior(a.data, b.data, false), interior(b.data, a.data, true)
	for i, method := range []func(*Matrix, *Matrix) (*SpanPlan, error){PrepareSpans, PrepareRowSpans, PrepareColSpans} {
		p, err := method(a, b)
		if err != nil {
			t.Fatal(err)
		}
		if pm, pk, pn := p.Dims(); pm != m || pk != k || pn != n {
			t.Fatal("wrong dimensions")
		}
		col := i == 2 || i == 0 && v < u
		size := 2 * n
		if col {
			size = 2 * m
		}
		if a.Count() == 0 || b.Count() == 0 {
			col = false
			size = 0
		}
		c := p.Counts()
		if p.ByColumn() != col || p.WorkLen() != size || c.Visits != []uint64{min(u, v), u, v}[i] ||
			c.Rows+c.Cols != c.Visits || col && c.Rows > 0 || !col && c.Cols > 0 {
			t.Fatal("span counts", i, m, k, n, c, u, v, col, p.ByColumn())
		}
		if p.Bytes() < 0 {
			t.Fatal("span capacity")
		}
		storage := make([]int64, m*n+2)
		work := make([]int64, size+2)
		for i := range work {
			work[i] = -7
		}
		for i := range storage {
			storage[i] = 9
		}
		for range 2 {
			if err := p.Mul(storage[1:1+m*n], work[1:1+size]); err != nil || !slices.Equal(want, storage[1:1+m*n]) || storage[0] != 9 || storage[1+m*n] != 9 || work[0] != -7 || work[size+1] != -7 {
				t.Fatal("span", i, m, k, n, err, want, storage)
			}
		}
		if p.Mul(nil, nil) != ErrShape || size > 0 && p.Mul(storage[1:1+m*n], work[:size-1]) != ErrShape {
			t.Fatal("span shape")
		}
	}
}

func TestSpanBounds(t *testing.T) {
	v := []int32{math.MinInt32, math.MaxInt32}
	a, _ := Pack(v, 2, 1)
	b, _ := Pack(v, 1, 2)
	verifySpans(t, a, b, 2, 1, 2, direct(v, v, 2, 1, 2))
	if _, err := PrepareSpans(b, a); err != ErrRange {
		t.Fatal(err)
	}
	if _, err := PrepareSpans(nil, b); err != ErrShape {
		t.Fatal(err)
	}
}

func TestBlockSpans(t *testing.T) {
	for w := 2; w <= 9; w++ {
		q := w * w
		var e []Entry
		for i := range q {
			for j := 0; j < w; j++ {
				v := int64(2)
				if i%w == j {
					v++
				}
				e = append(e, Entry{int32(i), int32(i/w*w + j), v})
			}
		}
		a, x := operand(t, q, q, e)
		p, err := PrepareSpans(a, a)
		if err != nil || p.Counts().Visits != uint64(q*w*(w-2)) {
			t.Fatal("interior", err, w)
		}
		verifySpans(t, a, a, q, q, q, direct(x, x, q, q, q))
	}
}
