package residual

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func TestFromPath(t *testing.T) {
	rng := rand.New(rand.NewPCG(723, 44))
	for trial := range 140 {
		m, k := 1+rng.IntN(100), 1+rng.IntN(42)
		a := make([]float32, m*k)
		for i := range a {
			if trial == 0 {
				continue
			}
			if i >= k && rng.IntN(9) < trial%9 {
				a[i] = a[i-k]
			} else {
				a[i] = float32(rng.IntN(7) - 3)
			}
		}
		p, ok := TryLeft(a, m, k, int64(m*k))
		if !ok {
			t.Fatal("failed valid path")
		}
		got, err := FromPath(p)
		if err != nil {
			t.Fatal(err)
		}
		want, err := EncodeBaseline(a, m, k)
		if err != nil || got.FallbackColumns() != 0 || got.Bytes() > p.Bytes() ||
			!slices.Equal(got.entries, want.entries) || !slices.Equal(got.offset, want.offset) || !slices.Equal(got.split, want.split) {
			t.Fatal("compressed and dense event streams disagree", trial, err)
		}
	}
}

func TestFromPathFallback(t *testing.T) {
	a := []float32{1, 1, 0, 0x1p-30, 0x1p-30}
	l, ok := TryLeft(a, 5, 1, 5)
	if !ok {
		t.Fatal("failed initial path")
	}
	p, err := FromPath(l)
	if err != nil || p.FallbackColumns() != 1 || p.Changes() != 3 {
		t.Fatal(p, err)
	}
	x := make([]float32, 5)
	p.Unpack(x)
	if !slices.Equal(a, x) {
		t.Fatal(x)
	}
	l.data.value[1] = 0x1p-30
	if _, err := FromPath(l); err != ErrChanges {
		t.Fatal(err)
	}
	l.data.parent[3] = 0
	if _, err := FromPath(l); err != ErrOptions {
		t.Fatal(err)
	}
	if _, err := FromPath(Left{}); err != ErrShape {
		t.Fatal(err)
	}
}

func TestLargeImplicitMatrix(t *testing.T) {
	// More than 4 GB as a dense left matrix; no large allocation.
	const m, k = 32768, 32768
	p, err := FromChanges(m, k, 7, []Change{{0, 1, 1}, {5000, 2, 4}, {5001, 2, -4}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	q, err := FromPath(p.Left())
	if err != nil || q.Changes() != 1 || q.Corrections() != 1 {
		t.Fatal(q, err)
	}
	b := make([]float32, k*7)
	b[12], b[19] = 3, 5
	c := make([]float32, m*7)
	q.Mul(c, b, make([]float32, 7), 7)
	for i := range m {
		v := float32(3)
		if i == 5000 {
			v += 20
		}
		if c[i*7+5] != v {
			t.Fatal(i, c[i*7+5], v)
		}
	}
}
