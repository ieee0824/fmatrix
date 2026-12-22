package lowbit

import (
	"math/rand/v2"
	"slices"
	"testing"
)

// Exhaust all pairs with both extreme x values. The production kernel
// should take the balanced route for exactly 248 of the 256 symbols.
func TestBalanceAlphabet(t *testing.T) {
	const k = 32
	a, x := make([]int8, 8*k), make([]int8, k)
	sc := make([]float32, 16)
	for i := range sc {
		sc[i] = 1
	}
	for i := range x {
		x[i] = -128
		if i >= 16 {
			x[i] = 127
		}
	}
	valid := 0
	for h := -8; h < 8; h++ {
		for lo := -8; lo < 8; lo++ {
			for i := range 4 * k {
				a[i], a[i+4*k] = int8(h), int8(lo)
			}
			l, _ := PackLeft(a, 8, k, 4)
			s, _ := l.WithScales(16, sc)
			b, err := s.Balance()
			if h == -8 && lo < 0 {
				if err != ErrBalance || b != nil {
					t.Fatal(h, lo, "invalid symbol")
				}
				continue
			}
			valid++
			if err != nil {
				t.Fatal(h, lo, err)
			}
			y := make([]float32, 8)
			if b.MulVec(y, x, nil, nil) != nil {
				t.Fatal("workspace")
			}
			for i, v := range y {
				if v != float32(-16*int(a[i*k])) {
					t.Fatal("alphabet", h, lo, i, v)
				}
			}
		}
	}
	if valid != 248 {
		t.Fatal(valid)
	}
}

func TestBalanceFormats(t *testing.T) {
	rng := rand.New(rand.NewPCG(7, 234))
	for _, dims := range [][3]int{{1, 13, 5}, {7, 32, 32}, {8, 96, 16}, {15, 75, 17}, {17, 1280, 512}, {16, 4480, 512}, {24, 4096, 32}, {32, 4096, 4096}} {
		m, k, g := dims[0], dims[1], dims[2]
		a, x := make([]int8, m*k), make([]int8, k)
		for i := range a {
			a[i] = int8(rng.IntN(15) - 7)
		}
		for i := range x {
			x[i] = int8(rng.Uint32())
		}
		sc := make([]float32, m*((k+g-1)/g))
		for i := range sc {
			sc[i] = rng.Float32()
		}
		l, _ := PackLeft(a, m, k, 4)
		p, _ := l.Index(6)
		q, _ := l.IndexRows()
		e, _ := l.Compress()
		for _, makeScaled := range []func(int, []float32) (*ScaledLeft, error){l.WithScales, p.WithScales, q.WithScales, e.WithScales} {
			s, err := makeScaled(g, sc)
			if err != nil {
				t.Fatal("with scales", err)
			}
			b, err := s.Balance()
			if err != nil {
				t.Fatal(dims, err)
			}
			if twice, err := b.Balance(); err != nil || twice != b {
				t.Fatal("not idempotent")
			}
			work, n := s.Workspace()
			if w, r := b.Workspace(); w != work || r != 0 || n == 0 || s.Bytes() != b.Bytes() {
				t.Fatal("storage")
			}
			mem, sums := make([]int8, work), make([]int32, n)
			got, want := make([]float32, m), make([]float32, m)
			if s.MulVec(want, x, mem, sums) != nil || b.MulVec(got, x, mem, nil) != nil || !slices.Equal(got, want) {
				t.Fatal("values", dims, got, want)
			}
			if testing.AllocsPerRun(2, func() { b.MulVec(got, x, mem, nil) }) != 0 {
				t.Fatal("allocation")
			}
		}
	}
}

func TestBalanceReject(t *testing.T) {
	const k = 64
	a := make([]int8, 8*k)
	a[0], a[4*k] = -8, -1
	l, _ := PackLeft(a, 8, k, 4)
	raw, _ := l.WithScales(k, make([]float32, 8))
	if b, err := raw.Balance(); b != nil || err != ErrBalance {
		t.Fatal("raw")
	}
	e, _ := l.Compress()
	enc, _ := e.WithScales(k, make([]float32, 8))
	if b, err := enc.Balance(); b != nil || err != ErrBalance {
		t.Fatal("rANS")
	}
	for _, more := range []bool{false, true} {
		if more {
			a[1] = 1
		}
		l, _ := PackLeft(a, 8, k, 4)
		p, _ := l.Index(1)
		if more != (len(p.literal) > 0) {
			t.Fatal("expected one literal stream")
		}
		s, _ := p.WithScales(k, make([]float32, 8))
		if b, err := s.Balance(); b != nil || err != ErrBalance {
			t.Fatal("indexed", more)
		}
	}
	u, _ := PackLeft(a, 8, k, 8)
	s, _ := u.WithScales(k, make([]float32, 8))
	if _, err := s.Balance(); err != ErrWidth {
		t.Fatal("width")
	}
}
