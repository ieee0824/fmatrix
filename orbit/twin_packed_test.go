package orbit

import (
	"math/rand/v2"
	"slices"
	"testing"
	"unsafe"
)

func twinCheckPacked(t *testing.T, p *TwinPlan, a []int64) *TwinPacked {
	t.Helper()
	q := p.Pack()
	m, n := p.Rows(), p.Cols()
	st := q.Stats()
	m1, a1 := p.Operations()
	m2, a2 := q.Operations()
	if m1 != m2 || a1 != a2 || q.Lower() != p.Lower() || q.Rows() != m || q.Cols() != n ||
		st.PayloadBytes != st.RowBytes+st.ColBytes+st.PositionBytes+st.ValueBytes ||
		st.RowBytes > 8*uint64(p.RowLinks()) || st.ColBytes > 8*uint64(p.ColLinks()) ||
		st.PositionBytes+st.ValueBytes > 13*uint64(len(p.terms)) ||
		q.RetainedBytes() != st.PayloadBytes+uint64(unsafe.Sizeof(*q)) ||
		q.RetainedBytes() > p.RetainedBytes() {
		t.Fatal("size or arithmetic", st, q.RetainedBytes(), p.RetainedBytes())
	}
	for _, w := range []int{1, 4, 7} {
		x := make([]int64, n*w)
		for i := range x {
			x[i] = int64(uint64(i+1) * 0x9e3779b97f4a7c15)
		}
		work := make([]int64, q.WorkLen(w))
		want := make([]int64, m*w)
		if len(work) != p.WorkLen(w) || p.Mul(want, x, w, work) != nil {
			t.Fatal("reference")
		}
		if a != nil {
			dense := make([]int64, len(want))
			for i, v := range a {
				for j := range w {
					dense[(i/n)*w+j] += v * x[(i%n)*w+j]
				}
			}
			if !slices.Equal(dense, want) {
				t.Fatal("dense reference")
			}
		}
		buf := make([]int64, max(m, n)*w)
		y := buf[:len(want)]
		if q.Mul(y, x, w, work[:len(work)-1]) != ErrWork || q.Mul(y, nil, w, work) != ErrShape {
			t.Fatal("validation")
		}
		copy(buf, x)
		if err := q.Mul(y, buf[:len(x)], w, work); err != nil || !slices.Equal(y, want) {
			t.Fatal("product", w, err, st)
		}
		if testing.AllocsPerRun(2, func() {
			if q.Mul(y, x, w, work) != nil {
				panic("packed multiply")
			}
		}) != 0 {
			t.Fatal("allocated")
		}
	}
	return q
}

func TestTwinPackedChains(t *testing.T) {
	const d = 16
	for _, shift := range []int{0, 1, 2} {
		r, c := twinStar(d), twinStar(d)
		for i := range d {
			if shift > 0 {
				r.order[i], c.order[i] = (3*i+1)%d, (5*i+3)%d
			}
			if i > 0 {
				r.parent[r.order[i]] = r.order[i-1]
				c.parent[c.order[i]] = c.order[i-1]
			}
		}
		a := make([]int64, d*d)
		for i, x := range r.order {
			for j, y := range c.order {
				for z := 0; z <= i; z++ {
					v := z
					if shift == 2 {
						v = (z + 1) % d
					}
					if v <= j {
						a[x*d+y]++
					}
				}
			}
		}
		p := twinMaterialize(a, d, d, r, c, 0)
		q := twinCheckPacked(t, p, a)
		want := [...]uint64{0, 2 * d, 3 * d}[shift]
		if q.Stats().PayloadBytes != want {
			t.Fatal(shift, q.Stats())
		}
	}
}

func TestTwinPackedGeneral(t *testing.T) {
	rng := rand.New(rand.NewPCG(12, 87))
	shape := func(d int) twinShape {
		x := twinStar(d)
		x.order = rng.Perm(d)
		for j, v := range x.order {
			if j > 0 && rng.IntN(5) != 0 {
				x.parent[v] = x.order[rng.IntN(j)]
				x.negative[v] = rng.IntN(2) == 0
			}
		}
		return x
	}
	for rep := range 24 {
		m, n := 1+rng.IntN(27), 1+rng.IntN(29)
		a := make([]int64, m*n)
		for i := range a {
			switch rep % 4 {
			case 0:
				a[i] = int64(rng.Uint64())
			case 1:
				a[i] = int64(rng.IntN(3) - 1)
			case 2:
				if rng.IntN(7) == 0 {
					a[i] = -1 << 63
				}
			}
		}
		twinCheckPacked(t, twinMaterialize(a, m, n, shape(m), shape(n), 0), a)
	}
	// Multiple high-part bits in both the root and position streams.
	p := &TwinPlan{m: 401, n: 509, row: shape(401).steps(false), col: shape(509).steps(true)}
	for i := range 900 {
		id := (i*113 + 13) % (p.m * p.n)
		p.terms = append(p.terms, twinTerm{int32(id / p.n), int32(id % p.n), [...]int64{1, -1, 1, 1 << 45}[i%4]})
	}
	twinCheckPacked(t, p, nil)
}

func TestTwinPackedValues(t *testing.T) {
	for _, a := range [][]int64{
		{1, 1, 1}, {-1, -1, -1}, {-1, 1, -1}, {-128, 128, -128}, {128, -128},
		{1<<63 - 1, -1 << 63, 1, 2, -1}, {-1 << 63, -1 << 63}, {32767, -32768, 128},
	} {
		p := &TwinPlan{m: 1, n: len(a)}
		for i, v := range a {
			p.terms = append(p.terms, twinTerm{0, int32(i), v})
		}
		twinCheckPacked(t, p, a)
	}
}
