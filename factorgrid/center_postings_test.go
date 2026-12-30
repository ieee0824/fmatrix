package factorgrid

import "testing"

func centerBall(v uint64) []uint64 {
	a := []uint64{v}
	for i := range 64 {
		a = append(a, v^(uint64(1)<<i))
	}
	return a
}
func centerProfile() []int64 {
	f := make([]int64, 65)
	a, b := int64(1), int64(1)
	for i := range f {
		f[i] = a + b
		a *= 3
		b *= 2
	}
	return f
}
func TestCenterProjection(t *testing.T) {
	const a = uint64(0xffffffff)
	x, y := centerBall(a), centerBall(^a)
	cases := append(centerSamples(384),
		centerExample{x, y, a, ^a, centerProfile()},
		centerExample{x, y, 0, 0, centerProfile()},
		centerExample{x, y, a, a, centerProfile()},
		centerExample{[]uint64{^uint64(0)}, centerBall(0), 0, 0, []int64{9, 12}},
		centerExample{[]uint64{0, 1, 2, 3}, []uint64{0, 4, 8, 12}, 0, 0, []int64{1}},
	)
	for _, e := range cases {
		for _, method := range []CenterMethod{CenterHistogram, CenterPostings} {
			c := e.compile(t, method)
			limits := c.Compiled()
			if _, err := CompileCentered(e.x, e.y, e.p, e.q, e.f, method, limits); err != nil {
				t.Fatal(method, err)
			}
			limits.Visits--
			if _, err := CompileCentered(e.x, e.y, e.p, e.q, e.f, method, limits); err != ErrCenterLimit {
				t.Fatal(method, limits, err)
			}
		}
	}
}
func TestCenterOneCorrection(t *testing.T) {
	// 64 shared flips, just one affected pair.
	x := []uint64{^uint64(0), 0}
	e := centerExample{x, x, 0, 0, centerProfile()}
	p := e.compile(t, CenterPostings)
	s := p.Stats()
	if p.Compiled().Visits != 4+1+64+64 || s.Multiplies != 2 || s.Additions != 2 {
		t.Fatal(p.Compiled(), s)
	}
	// At the first position the signs disagree, at the second they
	// agree. The pair is still visited twice, but no correction survives.
	e = centerExample{[]uint64{2}, []uint64{3}, 1, 0, []int64{8, 4}}
	p = e.compile(t, CenterPostings)
	if p.Stats().Multiplies != 1 || p.Stats().Additions != 0 {
		t.Fatal(p.Stats())
	}
}
