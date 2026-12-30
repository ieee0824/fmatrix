package productgrid

import (
	"math"
	"testing"
)

func TestStream(t *testing.T) {
	check := func(a []int64, n int) {
		t.Helper()
		p, e := CompileFlexible(a, n)
		if e != nil {
			t.Fatal(e)
		}
		q := p.Packed()
		if p == q || q.Packed() != q || p.Stats() != q.Stats() || p.RetainedBytes() <= q.RetainedBytes() {
			t.Fatal(p.Stats(), q.Stats(), p.RetainedBytes(), q.RetainedBytes())
		}
		for h, layer := range q.dual {
			if layer != nil || len(q.streams[h]) == 0 {
				t.Fatal(h)
			}
		}
		checkProducts(t, a, n, q)
		x, y, w := make([]int64, n), make([]int64, n), make([]int64, n)
		if testing.AllocsPerRun(10, func() { _ = q.Mul(y, x, 1, w) }) != 0 {
			t.Fatal("alloc")
		}
		t.Log("order", n, "steps", p.Stats(), "unpacked", p.RetainedBytes(), "packed", q.RetainedBytes())
	}
	for _, widths := range [][]int{{2, 3, 2, 4}, {2, 2, 2, 2, 2, 2, 2, 2, 2}} {
		check(symbolGrid(widths, 7))
	}
	// Ten-byte factors exceed a signed word as positive integers.
	a, n := symbolGrid([]int{2, 2, 2, 2, 2}, 11)
	for i := range a {
		a[i] *= int64(100000007 + 2*(i%n))
	}
	check(a, n)
	p, e := CompileFlexible([]int64{math.MinInt64, 1, 1, math.MinInt64}, 2)
	if e != nil {
		t.Fatal(e)
	}
	checkProducts(t, []int64{math.MinInt64, 1, 1, math.MinInt64}, 2, p.Packed())
}
