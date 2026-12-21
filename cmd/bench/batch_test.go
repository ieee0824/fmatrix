package main

import (
	"fmatrix/internal/fixture"
	"math/rand/v2"
	"slices"
	"testing"
)

func TestDistinctRightOperands(t *testing.T) {
	const m, k, n = 149, 131, 39
	a, b := fixture.Diagonal(m, k, n, rand.New(rand.NewPCG(2011, m*k+n)))
	p := problem{m, k, n, "diagonal", a, b, make([]float32, m*n)}
	s := makeBatch(p, 2011, 8, 64)
	short := makeBatch(p, 2011, 4, 64)
	seen := map[digest]bool{}
	for j, r := range s.rights {
		if j < 4 && !slices.Equal(r, short.rights[j]) {
			t.Fatal("changed prefix")
		}
		want := s.reference(r)
		if seen[want] {
			t.Fatal("repeated product", j)
		}
		seen[want] = true
	}
	methods := s.methods(64)
	s.verify(methods, 2011, 64)
	want := s.reference(s.rights[7])
	for _, f := range methods {
		clear(s.c)
		f.run()
		if productHash(s.c) != want {
			t.Fatal(f.name, "failed to compute final right operand")
		}
	}
}

func TestReferenceSmall(t *testing.T) {
	b := batch{problem: problem{m: 2, k: 3, n: 2, a: []float32{1, -2, 0, 4, 3, 2}}}
	r := []float32{2, -3, 1, 0, 5, 1}
	if b.reference(r) != productHash([]float32{0, -3, 21, -10}) {
		t.Fatal("incorrect integral reference")
	}
	r[4] = .5
	defer func() {
		if recover() == nil {
			t.Fatal("non-integral input accepted")
		}
	}()
	b.reference(r)
}
