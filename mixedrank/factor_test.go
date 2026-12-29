package mixedrank

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"
)

var methods = []Options{{Mode: Greedy}, {Mode: Probe}, {Mode: RowsOnly}, {Mode: ColsOnly}, {Mode: Exact},
	{Mode: Limited, Depth: 1}, {Mode: Limited, Depth: 2}, {Mode: Limited, Depth: 4}}

func checkSmall(t *testing.T, a []uint16, d Shape) {
	t.Helper()
	best := bruteSplit(a, d)
	for _, opt := range methods {
		split, w, err := Assign(a, d, opt)
		if err != nil {
			t.Fatal(err)
		}
		p, s, err := Compile(a, d, split)
		r, c := scores(a, d, split.ByRow)
		if err != nil || r != s.Rank || s.Rank > w.RankCeiling || c != s.Multiplies ||
			s.RankLower != len(split.Witness) || s.RankLower > best.rank || s.Rank < best.rank ||
			s.Lower > best.cost || s.Multiplies < best.cost || s.Multiplies > len(a) ||
			s.Lower < min(d.Height, d.Width)*s.RankLower || s.Additions != c-s.ContributingRows ||
			s.Fallbacks != 0 || w.Initial+w.Augments != s.RankLower {
			t.Fatal("certificate", a, d, opt, best, s, w, r, c, err)
		}
		switch opt.Mode {
		case Exact:
			if !s.OptimalRank() || s.Rank != best.rank || w.RankCeiling != s.Rank {
				t.Fatal("optimum", a, d, s, w, best)
			}
		case Greedy:
			if r > 2*s.RankLower {
				t.Fatal("greedy", s)
			}
		case Limited:
			if w.RankCeiling > s.RankLower+s.RankLower/opt.Depth {
				t.Fatal("layer bound", s, w)
			}
		}
		if d.Rows == d.Cols && d.Height == d.Width && d.Height*d.Height == d.Rows {
			if opt.Mode == Greedy && c > 4*best.cost || opt.Mode == Exact && c > 2*best.cost {
				t.Fatal("pivot cost", best, s)
			}
		}
		checkField(t, p, d, a)
	}
}

func checkField(t *testing.T, p interface {
	WorkLen() int
	Mul([]uint16, []uint16, int, []uint64) error
}, d Shape, a []uint16) {
	t.Helper()
	for _, n := range []int{1, 3} {
		x := make([]uint16, d.Cols*n)
		for k := range x {
			x[k] = uint16(65535 - 16381*k)
		}
		z := make([]uint16, d.Rows*n)
		w := make([]uint64, p.WorkLen())
		for j := range w {
			w[j] = math.MaxUint64
		}
		for i := range z {
			z[i] = 65535
		}
		if err := p.Mul(z, x, n, w); err != nil {
			t.Fatal(err)
		}
		for i, r := range z {
			var want uint64
			for j := range d.Cols {
				want += uint64(a[(i/n)*d.Cols+j]) * uint64(x[j*n+i%n])
			}
			if r != uint16(want%Prime) {
				t.Fatal("product", i, r, want%Prime, n, d, a)
			}
		}
	}
}

func TestMixed(t *testing.T) {
	rng := rand.New(rand.NewPCG(20261229, 9901))
	dims := []Shape{{1, 1, 1, 1}, {3, 5, 1, 5}, {4, 6, 2, 3}, {6, 6, 3, 2}, {4, 4, 2, 2}, {3, 9, 1, 3}, {9, 9, 3, 3}, {6, 8, 2, 4}, {8, 4, 4, 1}}
	var masks int
	for trial := range 940 {
		d := dims[trial%len(dims)]
		a := make([]uint16, d.Rows*d.Cols)
		for i := range a {
			switch trial % 7 {
			case 0: // zero
			case 1:
				a[i] = 1
			case 2, 3:
				a[i] = uint16(rng.IntN(2))
			case 4:
				a[i] = uint16(rng.IntN(4))
			case 5:
				a[i] = uint16(rng.IntN(Prime))
			case 6:
				if rng.IntN(4) == 0 {
					a[i] = Prime - 1
				}
			}
		}
		checkSmall(t, a, d)
		masks += 1 << ((d.Rows / d.Height) * (d.Cols / d.Width))
	}
	t.Log("orientations", masks, "tested assignments", 940*len(methods))
}

func checkInteger(t *testing.T, a []int64, d Shape, opt Options) Stats {
	t.Helper()
	copyA := slices.Clone(a)
	p, s, split, err := CompileInteger(copyA, d, opt)
	if err != nil || s.Lower > s.Multiplies || s.RankLower > s.Rank {
		t.Fatal("integer plan", err, s)
	}
	clear(copyA)
	clear(split.ByRow)
	clear(split.Witness)
	if p.RetainedBytes() == 0 {
		t.Fatal("empty byte count")
	}
	for _, n := range []int{1, 4} {
		w := make([]int64, p.WorkLen())
		for i := range w {
			w[i] = -489
		}
		x := make([]int64, d.Cols*n)
		y := make([]int64, d.Rows*n)
		for i := range y {
			y[i] = -223
		}
		for pass := range 2 {
			for i := range x {
				x[i] = int64(i+7) * (0x7148123456abcef + int64(pass))
			}
			if err := p.Mul(y, x, n, w); err != nil {
				t.Fatal(err)
			}
			for i, q := range y {
				var want int64
				for j := range d.Cols {
					want += a[(i/n)*d.Cols+j] * x[j*n+i%n]
				}
				if want != q {
					t.Fatal("lift mismatch", i, q, want, d, s)
				}
			}
		}
	}
	return s
}
func TestLifting(t *testing.T) {
	rng := rand.New(rand.NewPCG(20261229, 9902))
	for trial := range 400 {
		h, w := rng.IntN(4)+1, rng.IntN(3)+1
		d := Shape{h * (1 + rng.IntN(5)), w * (1 + rng.IntN(6)), h, w}
		a := make([]int64, d.Rows*d.Cols)
		for i := range a {
			switch trial % 6 {
			case 0:
				a[i] = int64(rng.Uint64())
			case 1:
				a[i] = int64(rng.IntN(3) - 1)
			case 2:
				a[i] = math.MinInt64
			case 3:
				a[i] = Prime * int64(rng.IntN(19))
			case 4:
				a[i] = int64((i/d.Cols + 1) * (i%d.Cols + 3))
			}
		}
		for _, o := range methods {
			checkInteger(t, a, d, o)
		}
	}

	d := Shape{2, 4, 2, 2}
	for _, x := range []struct {
		a        []int64
		fallback int
	}{
		{[]int64{1, 1, 3, 5, 2, 3, 6, 15}, 0},
		{[]int64{1, 1, 3 + Prime, 5, 2, 3, 6, 15}, 1},
		{[]int64{2, 1, 1, 5, 4, 3, 2, 15}, 1}, // 1/2 has no exact short lift
		{[]int64{Prime, 0, 0, 0, 0, 0, 0, 0}, 1},
	} {
		if s := checkInteger(t, x.a, d, Options{Mode: RowsOnly}); s.Fallbacks != x.fallback {
			t.Fatal("fallback", x, s)
		}
	}
}
func TestContracts(t *testing.T) {
	d := Shape{4, 4, 2, 2}
	a := bitsOf("1000 0101 1000 0010")
	cut, w, e := Assign(a, d, Options{Mode: Exact})
	if e != nil || len(cut.Witness) != 4 || w.Initial != 3 || w.Augments != 1 {
		t.Fatal("exchange", e, cut, w)
	}
	foundZero := false
	for _, x := range cut.Witness {
		i := (x.Block/2*2+x.P)*4 + x.Block%2*2 + x.Q
		foundZero = foundZero || a[i] == 0
	}
	if !foundZero {
		t.Fatal("zero intersection required")
	}
	p, s, e := Compile(a, d, cut)
	if e != nil || s.Rank != 4 || !s.OptimalRank() || p.RetainedBytes() == 0 {
		t.Fatal(e, s)
	}
	checkField(t, p, d, a)
	if alloc := testing.AllocsPerRun(10, allocCase(p, d)); alloc != 0 {
		t.Fatal(alloc)
	}
	if p.Mul(nil, nil, 1, nil) != ErrWork || p.Mul(make([]uint16, 4), a[:4], 1, nil) != ErrWork {
		t.Fatal("work")
	}
	if _, _, err := Compile(a, d, Split{}); err != ErrSplit {
		t.Fatal(err)
	}
	cut.Witness[0] = cut.Witness[1]
	if _, _, err := Compile(a, d, cut); err != ErrSplit {
		t.Fatal(err)
	}

	cut.Witness[0] = Pair{100, -1, 0}
	if _, _, err := Compile(a, d, cut); err != ErrSplit {
		t.Fatal(err)
	}
	for _, o := range []Options{{Mode: 100}, {Mode: Limited}, {Depth: 2}} {
		if _, _, err := Assign(a, d, o); err != ErrOptions {
			t.Fatal(err)
		}
	}
	for _, s := range []Shape{{0, 1, 1, 1}, {4, 4, 3, 2}, {3, 8, 1, 2}} {
		if _, _, err := Assign(a, s, Options{}); err != ErrShape {
			t.Fatal(err)
		}
	}
	a[0] = Prime
	if _, _, err := Assign(a, d, Options{}); err != ErrShape {
		t.Fatal(err)
	}
}
func allocCase(p *Matrix, d Shape) func() {
	y, x, w := make([]uint16, d.Rows), make([]uint16, d.Cols), make([]uint64, p.WorkLen())
	return func() {
		if p.Mul(y, x, 1, w) != nil {
			panic("product")
		}
	}
}
