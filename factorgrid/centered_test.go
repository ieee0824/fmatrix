package factorgrid

import (
	"math/bits"
	"math/rand/v2"
	"slices"
	"testing"
)

type centerExample struct {
	x, y []uint64
	p, q uint64
	f    []int64
}

func (e centerExample) dense() []int64 {
	a := make([]int64, len(e.x)*len(e.y))
	for i, r := range e.x {
		for j, c := range e.y {
			if t := bits.OnesCount64(r & c); t < len(e.f) {
				a[i*len(e.y)+j] = e.f[t]
			}
		}
	}
	return a
}

func (e centerExample) check(t *testing.T, p *Centered) {
	t.Helper()
	a := e.dense()
	if p.Rows() != len(e.x) || p.Cols() != len(e.y) || p.RetainedBytes() == 0 {
		t.Fatal("metadata")
	}
	rng := rand.New(rand.NewPCG(389, 55))
	w := make([]int64, p.WorkLen())
	for i := range w {
		w[i] = -17
	}
	for _, tr := range []bool{false, true} {
		l, r := p.Rows(), p.Cols()
		mul := p.Mul
		if tr {
			l, r = r, l
			mul = p.MulTranspose
		}
		for _, k := range []int{1, 4} {
			x, y := make([]int64, k*r), make([]int64, k*l)
			for i := range x {
				x[i] = int64(rng.Uint64())
			}
			for i := range y {
				y[i] = 17
			}
			want := reference(a, x, len(e.x), len(e.y), k, tr)
			if err := mul(y, x, k, w); err != nil || !slices.Equal(y, want) {
				t.Fatal(e, tr, k, err, y, want)
			}
			if l == r {
				if err := mul(x, x, k, w); err != nil || !slices.Equal(x, want) {
					t.Fatal("alias", err)
				}
			}
		}
	}
}

func centerSamples(n int) []centerExample {
	const hi = uint64(1) << 63
	cases := []centerExample{
		{[]uint64{0, 0}, []uint64{0}, 3, 3, []int64{7}},
		{[]uint64{1}, []uint64{2}, 2, 1, []int64{1}},
		{[]uint64{hi, 1, 0, hi + 1}, []uint64{hi, hi + 1, 1, 0}, hi, 0, []int64{-1 << 63, 1, 0}},
		{[]uint64{1}, []uint64{1}, 0, 0, []int64{15}},
		{[]uint64{0, 0, 1, 1}, []uint64{1, 2, 2}, 2, 1, []int64{0, 0}},
	}
	rng := rand.New(rand.NewPCG(39815, 33))
	for trial := range n {
		k := 1 + rng.IntN(9)
		mask := uint64(1)<<k - 1
		rot := rng.IntN(64)
		r, s := rng.Uint64(), rng.Uint64()
		makeSide := func(base uint64, length int) []uint64 {
			out := make([]uint64, length)
			for i := range out {
				if i > 0 && rng.IntN(4) == 0 {
					out[i] = out[rng.IntN(i)]
				} else {
					out[i] = base ^ bits.RotateLeft64(rng.Uint64()&mask, rot)
				}
			}
			return out
		}
		m, l := 1+rng.IntN(16), 1+rng.IntN(16)
		if trial%4 == 0 {
			l = m
		}
		f := make([]int64, 65)
		for i := range f {
			f[i] = int64(rng.Uint64())
		}
		if trial%7 == 0 {
			for i := range f {
				f[i] = int64(i - 4)
			}
		}
		if trial%5 == 0 {
			f = f[:1+rng.IntN(64)]
		}
		cases = append(cases, centerExample{makeSide(r, m), makeSide(s, l), r, s, f})
	}
	return cases
}
func (e centerExample) compile(t *testing.T, m CenterMethod) *Centered {
	t.Helper()
	p, err := CompileCentered(e.x, e.y, e.p, e.q, e.f, m, CenterLimits{})
	if err != nil {
		t.Fatal(m, e, err)
	}
	e.check(t, p)
	return p
}
func TestCenterDirect(t *testing.T) {
	for _, e := range centerSamples(256) {
		e.compile(t, CenterDirect)
	}
}

func TestCenterLimits(t *testing.T) {
	a, b := []uint64{1, 1, 2}, []uint64{2, 3, 1, 3}
	f := []int64{4, 5}
	e := centerExample{a, b, 0, 0, f}
	p := e.compile(t, CenterDirect)
	if s := p.Stats(); s.CoreRows != 2 || s.CoreCols != 3 || s.Multiplies != 6 || s.Additions != 5 {
		t.Fatal(s)
	}
	lim := p.Compiled()
	if lim.Visits != 13 || lim.Gates != 11 {
		t.Fatal(lim)
	}
	call := func(m CenterMethod, l CenterLimits) error {
		_, err := CompileCentered(a, b, 0, 0, f, m, l)
		return err
	}
	if call(CenterDirect, lim) != nil || call(255, lim) != ErrShape {
		t.Fatal("exact limit")
	}
	for _, v := range []CenterLimits{{1, 2}, {12, 11}, {13, 10}, {13, 1}} {
		if call(CenterDirect, v) != ErrCenterLimit {
			t.Fatal("short", v)
		}
	}
	for _, v := range []CenterLimits{{-1, 0}, {0, -1}, {linearMax + 1, 0}} {
		if call(CenterDirect, v) != ErrShape {
			t.Fatal("invalid", v)
		}
	}
	x := []int64{5, 2, 0, 1}
	y := make([]int64, len(a))
	work := make([]int64, p.WorkLen())
	want := reference(e.dense(), x, len(a), len(b), 1, false)
	clear(a)
	clear(b)
	clear(f)
	if err := p.Mul(y, x, 1, work); err != nil || !slices.Equal(y, want) {
		t.Fatal("retained arguments", err)
	}
	if p.Mul(y, x, 0, work) != ErrShape || p.Mul(y, x, 1, work[:len(work)-1]) != ErrWork ||
		p.Mul(x[:3], x, 1, work) != ErrShape || p.MulTranspose(x, x[:3], 1, work) != ErrShape ||
		new(Centered).Mul(y, x, 1, nil) != ErrShape {
		t.Fatal("guards")
	}
	if n := testing.AllocsPerRun(100, func() {
		_ = p.Mul(y, x, 1, work)
		_ = p.MulTranspose(x, y, 1, work)
	}); n != 0 {
		t.Fatal(n)
	}
	for _, u := range [][]int64{nil, make([]int64, 66)} {
		if _, err := CompileCentered(a, b, 0, 0, u, CenterDirect, lim); err != ErrShape {
			t.Fatal("profile")
		}
	}
	if _, err := CompileCentered(nil, b, 0, 0, f, CenterDirect, lim); err != ErrShape {
		t.Fatal("labels")
	}
}
