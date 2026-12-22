package residual

import (
	"math"
	"testing"
)

func TestSelect(t *testing.T) {
	const m, k = 132, 145
	a := make([]float32, m*k)
	for i := range a {
		a[i] = 1
		if i%k <= i/k {
			a[i] = 3
		}
	}
	for _, n := range []int{1, 3, 17, 128, 193} {
		b := make([]float32, k*n)
		for kind := range 3 {
			for i := range b {
				switch kind {
				case 0:
					b[i] = 1
					if i/n <= i%n {
						b[i] = 3
					}
				case 1:
					b[i] = float32(i%13 - 6)
				case 2:
					b[i] = float32(i%15-7) * 0.25
				}
			}
			p, ok := TryExact(a, b, m, k, n)
			if !ok || !p.Grid().Exact() || p.Both() != (kind == 0 && n > 1) {
				t.Fatal(n, kind, p, ok)
			}
			if (p.Plan() != nil) != p.Both() || p.Stats().ScratchBytes != int64(8*p.ScratchWords()) {
				t.Fatal("inconsistent product metadata")
			}
			if p.RetainedBytes() >= 4*int64(len(a)+len(b)) || p.Stats().Products >= int64(m*k*n) {
				t.Fatal(p.Stats())
			}
			c := make([]float32, m*n)
			w := make([]uint64, p.ScratchWords())
			if testing.AllocsPerRun(3, func() { p.Mul(c, w) }) != 0 {
				t.Fatal("allocations")
			}
			for i, v := range c {
				var ref float64
				for j := range k {
					ref += float64(a[i/n*k+j]) * float64(b[j*n+i%n])
				}
				if float64(v) != ref {
					t.Fatal(n, kind, i, v, ref)
				}
			}
		}
		for _, v := range []float32{math.Float32frombits(1 << 31), float32(math.NaN()), float32(math.Inf(-1)), 0x1p-80} {
			b[len(b)-1] = v
			if _, ok := TryExact(a, b, m, k, n); ok {
				t.Fatal("bad dense input", n, v)
			}
		}
	}
	for j := range a {
		a[j] = float32(j % 15)
	}
	if _, ok := TryExact(a, a[:k], m, k, 1); ok {
		t.Fatal("selected an unrelated dense matrix")
	}
	defer func() {
		if recover() != ErrShape {
			t.Fatal("expected a shape error")
		}
	}()
	TryExact(nil, nil, 1, 1, 1)
}

func TestMixedDenseGrid(t *testing.T) {
	l, ok := TryLeft([]float32{1, 1, 1, 1}, 2, 2, 4)
	if !ok {
		t.Fatal("missing left")
	}
	for _, b := range [][]float32{{1, 1.5, 0, 0}, {4, 2, 0.5, 0.25}, {1, 0, 0, 1}, {0, 0, 0, 0}} {
		if _, ok := l.denseGrid(b, 2); !ok {
			t.Fatal(b)
		}
	}
}

func TestCoordinateProbe(t *testing.T) {
	// Both marginals are identical. Shifting which inner coordinates are
	// dense makes the potential products disappear.
	const m, k, n = 256, 64, 256
	a, b := make([]float32, m*k), make([]float32, k*n)
	for i := range m {
		for j := 0; j < 5; j++ {
			a[i*k+j] = float32(i % 2)
		}
	}
	for j := 0; j < 5; j++ {
		for h := range n {
			b[j*n+h] = float32(h % 2)
		}
	}
	if promising(a, b, m, k, n) {
		t.Fatal("missed overlapping changes")
	}
	copy(b[(k-5)*n:], b[:5*n])
	clear(b[:5*n])
	if !promising(a, b, m, k, n) {
		t.Fatal("missed disjoint support")
	}
	p, ok := TryExact(a, b, m, k, n)
	if !ok || p.Stats().Products != 0 {
		t.Fatal("disjoint support was rejected", ok)
	}
}
