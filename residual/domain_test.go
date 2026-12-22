package residual

import (
	"math"
	"math/rand/v2"
	"testing"
)

func TestDomain(t *testing.T) {
	for _, e := range []int{-149, -128, -7, 0, 7, 117} {
		g := Grid{e, 127}
		for z := -150; z <= 150; z++ {
			x := float32(math.Ldexp(float64(z), e))
			if g.Covers([]float32{0, x}) != (-127 <= z && z <= 127) {
				t.Fatalf("%+v failed %d", g, z)
			}
		}
		if e > -149 && g.Covers([]float32{float32(math.Ldexp(1, e-1))}) {
			t.Fatal("accepted fraction")
		}
	}
	for _, g := range []Grid{{}, {0, 127}, {-149, 1}, {127, 1}} {
		for _, x := range []float32{float32(math.Inf(-1)), float32(math.NaN()), math.Float32frombits(1 << 31)} {
			if g.Covers([]float32{0, x}) {
				t.Fatal("invalid input accepted")
			}
		}
	}
	for _, g := range []Grid{{math.MaxInt, 1}, {math.MinInt, 1}, {1, over}, {127, 2}} {
		if g.Covers(nil) || g.ExactWith(Grid{}) || (Grid{0, 1}).ExactWith(g) {
			t.Fatal("invalid domain", g)
		}
	}
	if !(Grid{0, 128}).ExactWith(Grid{-1, 1 << 17}) || (Grid{0, 128}).ExactWith(Grid{-1, 1<<17 + 1}) ||
		(Grid{-149, 1}).ExactWith(Grid{-1, 1}) || (Grid{126, 1}).ExactWith(Grid{2, 1}) {
		t.Fatal("grid product")
	}
}

// Independent oracle. Exhaust the 2^k sign vectors; the largest
// absolute value produced by a linear form is then its full L1 norm.
// Include every multiplication and partial sum in both operators.
func TestPeakBySignEnumeration(t *testing.T) {
	rng := rand.New(rand.NewPCG(853, 777))
	var vectors int
	for trial := range 200 {
		m, k := 2+rng.IntN(20), 1+rng.IntN(8)
		a := make([]float32, m*k)
		for h := range a {
			if h >= k && rng.IntN(3) == 0 {
				a[h] = a[h-k]
			} else {
				a[h] = float32(rng.IntN(11)-5) / 8
			}
		}
		f := forest{parent: make([]int32, m)}
		for step, i := range rng.Perm(m) {
			f.order = append(f.order, uint32(i))
			if step != 0 && rng.IntN(4) != 0 {
				f.parent[i] = int32(f.order[rng.IntN(step)]+1) * int32(2*rng.IntN(2)-1)
			}
		}
		l := Left{m, k, compress(a, m, k, f, false)}
		p, err := EncodeBaseline(a, m, k)
		if err != nil {
			t.Fatal(err)
		}
		n := 1 << k
		b, c, d := make([]float32, k*n), make([]float32, m*n), make([]float32, m*n)
		for t := range k {
			for j := range n {
				b[t*n+j] = float32(2*((j>>t)&1) - 1)
			}
		}
		l.Mul(c, b, n)
		p.Mul(d, b, make([]float32, n), n)
		var raw, state float64
		for j := range n {
			vectors++
			var y float64
			for i := range m {
				var want, delta float64
				for t := range k {
					x := float64(b[t*n+j])
					v := float64(a[i*k+t])
					want += v * x
					link := f.parent[i]
					if link != 0 {
						v -= math.Copysign(1, float64(link)) * float64(a[(int(max(link, -link))-1)*k+t])
					}
					delta += v * x
					raw = max(raw, math.Abs(delta), math.Abs(v*x))
				}
				raw = max(raw, math.Abs(want))
				for _, e := range p.entries[p.offset[i]:p.split[i]] {
					term := float64(e.x * b[int(e.j)*n+j])
					y += term
					state = max(state, math.Abs(y), math.Abs(term))
				}
				r := y
				for _, e := range p.entries[p.split[i]:p.offset[i+1]] {
					term := float64(e.x * b[int(e.j)*n+j])
					r += term
					state = max(state, math.Abs(r), math.Abs(term))
				}
				if r != want || float64(c[i*n+j]) != want || float64(d[i*n+j]) != want {
					t.Fatal("bad result", trial, i, j)
				}
			}
		}
		for g, want := range []float64{raw, state} {
			got := []Grid{l.PeakGrid(), p.PeakGrid()}[g]
			if math.Ldexp(float64(got.Units), got.Exponent) != want || !got.ExactWith(Grid{0, 127}) {
				t.Fatal(trial, g, got, want)
			}
		}
	}
	t.Log("distinct sign vectors per problem, summed", vectors)
}

func TestLongPeak(t *testing.T) {
	const m = 150001
	a := make([]float32, m)
	for i := range a {
		a[i] = float32(2*(i%2) - 1)
	}
	l, ok := TryLeft(a, m, 1, m)
	if !ok {
		t.Fatal("no path")
	}
	domain := Grid{0, 127}
	if g, ok := l.denseGrid([]float32{127}, 1); ok || l.PeakGrid() != (Grid{0, 2}) || !l.PeakGrid().ExactWith(domain) {
		t.Fatal("expected an improvement over total mass", g, l.PeakGrid())
	}
	p, err := FromPath(l)
	if err != nil || p.PeakGrid() != (Grid{0, 2}) {
		t.Fatal(err, p.PeakGrid())
	}
	for _, vals := range [][]float32{
		{math.SmallestNonzeroFloat32, math.MaxFloat32},
		{float32(1 << 24), 1}, {float32(1 << 23), 1<<23 + 1},
	} {
		l, err := WeightedLeft(vals, 1, 2, nil, 0)
		p, err2 := EncodeBaseline(vals, 1, 2)
		if err != nil || err2 != nil || l.PeakGrid().Units != over || p.PeakGrid().Units != over {
			t.Fatal(err, err2, l.PeakGrid(), p.PeakGrid())
		}
	}
}
