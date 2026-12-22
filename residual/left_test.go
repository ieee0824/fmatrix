package residual

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"
)

func TestLeftReuse(t *testing.T) {
	const m, k = 11, 55
	a := make([]float32, m*k)
	for i := range m {
		for t := range k {
			if t < i/2 {
				a[i*k+t] = float32(t + 1)
			}
		}
	}
	l, ok := TryLeft(a, m, k, 0)
	if !ok || l.Nonzeros() != 5 || l.Bytes() != 4*(m+1+m)+8*5 {
		t.Fatal(l, ok)
	}
	if _, ok := TryLeft(a, m, k, 4); ok {
		t.Fatal("left value limit")
	}
	rng := rand.New(rand.NewPCG(993, 442))
	for _, n := range []int{1, 7, 15, 16, 17, 30, 32, 127, 513} {
		b, c := make([]float32, k*n), make([]float32, m*n)
		for i := range b {
			b[i] = float32(rng.IntN(9) - 4)
		}
		for i := range c {
			c[i] = float32(math.NaN())
		}
		l.Mul(c, b, n)
		for i, v := range c {
			var y float32
			for j := range k {
				y += a[i/n*k+j] * b[j*n+i%n]
			}
			if v != y {
				t.Fatal(i, v, y)
			}
		}
	}
	for _, f := range []func(){func() { TryLeft(nil, m, k, 0) }, func() { TryLeft(a, m, k, -1) }, func() { l.Mul(nil, nil, 0) }} {
		func() {
			defer func() {
				if recover() == nil {
					t.Error("missing panic")
				}
			}()
			f()
		}()
	}
}

func TestVectorsAndGuards(t *testing.T) {
	rng := rand.New(rand.NewPCG(825, 92))
	for n := 0; n < 260; n++ {
		base, src, buf := make([]float32, n+4), make([]float32, n+5), make([]float32, n+4)
		for _, v := range [][]float32{base, src, buf} {
			for i := range v {
				v[i] = rng.Float32()*2 - 1
			}
		}
		want := slices.Clone(buf)
		x := rng.Float32()*2 - 1
		for i := range n {
			want[i+1] = base[i+2] + float32(src[i+3]*x)
		}
		update(buf[1:n+1], base[2:n+2], src[3:n+3], x)
		if !slices.Equal(want, buf) {
			t.Fatal("update", n)
		}
		for i := range n {
			want[i+1] += float32(src[i+3] * x)
		}
		update(buf[1:n+1], buf[1:n+1], src[3:n+3], x)
		if !slices.Equal(want, buf) {
			t.Fatal("in-place update", n)
		}
		for i := range n {
			want[i+1] = base[i+2] + x
		}
		addScalar(buf[1:n+1], base[2:n+2], x)
		if !slices.Equal(want, buf) {
			t.Fatal("add", n)
		}
	}
}
