package orbit

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func twinDirect(a, x []int64, m, n, w int) []int64 {
	y := make([]int64, m*w)
	for i := range m {
		for j := range n {
			for k := range w {
				y[i*w+k] += a[i*n+j] * x[j*w+k]
			}
		}
	}
	return y
}

func checkTwin(t *testing.T, p *TwinPlan, a []int64, m, n int, exact bool) {
	t.Helper()
	lower, err := TwinLower(a, m, n)
	h, k := p.Operations()
	if err != nil || p.Rows() != m || p.Cols() != n || p.Lower() < lower || p.Lower() > h+k ||
		exact && lower != h+k || k != h+p.RowLinks()+p.ColLinks() || p.RetainedBytes() < uint64(h*16) {
		t.Fatal("bad twin price", m, n, h, k, p.Lower(), lower, err)
	}
	for _, w := range []int{1, 4, 7} {
		work := make([]int64, p.WorkLen(w))
		if len(work) != n*w {
			t.Fatal("work length", len(work))
		}
		buf := make([]int64, (max(m, n)+1)*w)
		x, y := buf[w:(n+1)*w], buf[:m*w]
		for i := range x {
			x[i] = int64(uint64(i+1) * 0x9e3779b97f4a7c15)
		}
		x[0] = -1 << 63
		want := twinDirect(a, x, m, n, w)
		before := slices.Clone(buf)
		if p.Mul(y, x, w, work[:len(work)-1]) != ErrWork || p.Mul(y, x[1:], w, work) != ErrShape ||
			p.Mul(y[1:], x, w, work) != ErrShape || p.Mul(y, x, 0, work) != ErrShape || !slices.Equal(buf, before) {
			t.Fatal("unsafe write")
		}
		if err := p.Mul(y, x, w, work); err != nil || !slices.Equal(y, want) {
			t.Fatal("twin product", m, n, w, err)
		}
		if got := testing.AllocsPerRun(2, func() {
			if p.Mul(y, x, w, work) != nil {
				panic("mul")
			}
		}); got != 0 {
			t.Fatal("allocated", got)
		}
	}
}

func requireTwin(t *testing.T, a []int64, m, n int) *TwinPlan {
	t.Helper()
	old := slices.Clone(a)
	p, ok, err := RecognizeTwin(a, m, n)
	if err != nil || !ok || p == nil || !slices.Equal(a, old) {
		t.Fatal("missed", m, n, ok, err)
	}
	clear(a)
	checkTwin(t, p, old, m, n, true)
	return p
}

func TestTwinMatching(t *testing.T) {
	p := requireTwin(t, []int64{
		1, 1, 1, 1,
		1, 2, 2, 2,
		1, 2, 3, 3,
		1, 2, 3, 4,
	}, 4, 4)
	if p.Lower() != 14 || p.RowLinks() != 3 || p.ColLinks() != 3 {
		t.Fatal(p)
	}
	p = requireTwin(t, []int64{
		0, -3, 3, 1, 0,
		0, 3, -3, -1, 0,
		0, -1, 1, 1, 0,
		0, 0, 0, 0, 0,
	}, 4, 5)
	if p.Lower() != 8 || p.RowLinks() != 2 || p.ColLinks() != 2 {
		t.Fatal(p)
	}
	p = requireTwin(t, make([]int64, 6), 2, 3)
	if p.Lower() != 0 {
		t.Fatal(p)
	}
	const low int64 = -1 << 63
	requireTwin(t, []int64{low}, 1, 1)
	requireTwin(t, []int64{low, low, low, low + 7}, 2, 2)
	requireTwin(t, []int64{7, -7, 0, 0, -7, low + 7}, 3, 2)
	requireTwin(t, []int64{low, low, 0, 0, low, low}, 3, 2)
}

func TestTwinErrors(t *testing.T) {
	for _, shape := range [][2]int{{0, 0}, {-1, 2}, {1, 0}, {1, 2}, {2, maxElements}} {
		m, n := shape[0], shape[1]
		if p, ok, e := RecognizeTwin(nil, m, n); e != ErrShape || ok || p != nil {
			t.Fatal(shape)
		}
		if x, e := TwinLower(nil, m, n); e != ErrShape || x != 0 {
			t.Fatal(shape)
		}
	}
	for _, a := range [][]int64{{1, 1, 1, 0}, {3, 5, 7, 11}, {1, 2, 3, 4}} {
		if p, ok, e := RecognizeTwin(a, 2, 2); e != nil || p != nil || ok {
			t.Fatal("false acceptance", a, p, ok, e)
		}
	}
	var p *TwinPlan
	if p.WorkLen(1) != 0 || p.Mul(nil, nil, 1, nil) != ErrShape {
		t.Fatal("nil")
	}
	if new(TwinPlan).WorkLen(1) != 0 {
		t.Fatal("empty")
	}
}

// Construct by the path sums and scramble both axes, including
// independent signs and copies. Separate powers of two keep
// distinct subsets distinguishable even on different branches.
func TestTwinForests(t *testing.T) {
	r := rand.New(rand.NewPCG(75421, 114791))
	for trial := range 128 {
		h := 1 + r.IntN(63)
		m, n := h+r.IntN(6), h+r.IntN(6)
		d := make([]int64, h*h)
		for i, j := range r.Perm(h) {
			d[i*h+j] = int64(1) << i
		}
		edges := 0
		for axis := range 2 {
			for i := 1; i < h; i++ {
				k := r.IntN(i+1) - 1
				if trial%4 == 0 {
					k = i - 1
				}
				if k < 0 {
					continue
				}
				edges++
				for j := range h {
					if axis == 0 {
						d[i*h+j] += d[k*h+j]
					} else {
						d[j*h+i] += d[j*h+k]
					}
				}
			}
		}
		makeIDs := func(size int) []int {
			p := r.Perm(size)
			for j, x := range p {
				x++
				if x > h {
					x = r.IntN(h + 1)
					if x != 0 {
						edges++
					}
				}
				if r.IntN(2) != 0 {
					x = -x
				}
				p[j] = x
			}
			return p
		}
		rows, cols := makeIDs(m), makeIDs(n)
		a := make([]int64, m*n)
		for i, y := range rows {
			for j, x := range cols {
				if y == 0 || x == 0 {
					continue
				}
				u, v := max(y, -y)-1, max(x, -x)-1
				a[i*n+j] = d[u*h+v]
				if (x < 0) != (y < 0) {
					a[i*n+j] = -a[i*n+j]
				}
			}
		}
		p := requireTwin(t, a, m, n)
		if p.Lower() != 2*h+edges {
			t.Fatal(trial, p.Lower(), h, edges)
		}
	}
}
