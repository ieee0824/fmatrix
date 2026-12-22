package residual

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func TestOrder(t *testing.T) {
	const m, k, n = 97, 79, 89
	rng := rand.New(rand.NewPCG(51, 12))
	a, b := make([]float32, m*k), make([]float32, k*n)
	for i, r := range rng.Perm(m) {
		for j := range k {
			a[i*k+j] = 1
			if j*m < r*k {
				a[i*k+j] = 3
			}
		}
	}
	for i, r := range rng.Perm(n) {
		for j := range k {
			b[j*n+i] = 1
			if j*n < r*k {
				b[j*n+i] = 3
			}
		}
	}
	p, err := BySum(a, b, m, k, n)
	if err != nil || p.Stats().Products > 4*k {
		t.Fatal(err, p.Stats())
	}
	checkPlan(t, p, a, b, true)
	q := p.Intervals()
	if q.linear || !q.positive || q.IndexBytes() != 12*n || q.WorkBytes() != int64(8*(n+2)) {
		t.Fatal("invalid schedule")
	}
	if _, err := BySum(nil, b, m, k, n); err != ErrShape {
		t.Fatal(err)
	}
	defer func() {
		if recover() != ErrShape {
			t.Error("insufficient workspace")
		}
	}()
	q.Mul(make([]float32, m*n), nil)
}

func TestSweepRandomTrees(t *testing.T) {
	rng := rand.New(rand.NewPCG(135, 167))
	makeForest := func(n int) forest {
		f := forest{parent: make([]int32, n)}
		for pos, j := range rng.Perm(n) {
			f.order = append(f.order, uint32(j))
			if pos != 0 && rng.IntN(5) != 0 {
				link := int32(f.order[rng.IntN(pos)] + 1)
				if rng.IntN(2) == 0 {
					link = -link
				}
				f.parent[j] = link
			}
		}
		return f
	}
	for trial := 0; trial < 60; trial++ {
		m, k, n := rng.IntN(20)+1, rng.IntN(23)+1, rng.IntN(132)+1
		a, b := make([]float32, m*k), make([]float32, k*n)
		for _, x := range [][]float32{a, b} {
			for j := range x {
				if rng.IntN(8) == 0 {
					x[j] = float32(rng.IntN(9) - 4)
				}
			}
		}
		checkPlan(t, encode(a, b, m, k, n, makeForest(m), makeForest(n)), a, b, true)
	}
}

// Rounding prevents undoing a large addition by subtraction. The stored
// prefix is needed at the entry to the next independent branch.
func TestRestoreSavedPrefix(t *testing.T) {
	// The right forest has 0 as a root, with two children. The middle
	// output's correction rounds away the first output's small prefix.
	// Use two different inner terms so both input differences are exact.
	a := []float32{1, 1}
	b := []float32{1, 1, 1, 0, 1 << 25, 0}
	p := encode(a, b, 1, 2, 3, forest{parent: []int32{0}}, forest{parent: []int32{0, 1, 1}})
	c := make([]float32, 3)
	q := p.Intervals()
	q.Mul(c, q.NewWork())
	if !slices.Equal(c, []float32{1, 1 << 25, 1}) {
		t.Fatal(c)
	}
}

func TestDeep(t *testing.T) {
	const n = 100001
	a, b := []float32{2}, make([]float32, n)
	for i := range b {
		b[i] = float32(i % 2)
	}
	p := must(t, a, b, 1, 1, n, Options{})
	q := p.Intervals()
	if q.depth != n || !q.linear || !q.positive {
		t.Fatal("unexpected DFS schedule")
	}
	c := make([]float32, n)
	q.Mul(c, q.NewWork())
	for i, x := range c {
		if x != 2*b[i] {
			t.Fatal(i, x)
		}
	}
}
