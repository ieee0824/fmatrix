package arbor

import (
	"math/rand/v2"
	"testing"
)

func TestRecipeEdges(t *testing.T) {
	r := Recipe{1, 1}
	r[Header+1] = 1
	if !r.Valid(2, Tree) || r.Valid(2, Center) {
		t.Fatal("tree")
	}
	r[Header+1] = 2
	if r.Valid(2, Tree) {
		t.Fatal("cycle")
	}
	r[Header+1] = 1
	r[0], r[1] = 2, 2
	r[Header+2], r[Header+3] = 1, 2
	if r.Valid(3, Tree) {
		t.Fatal("repeated leaf")
	}
	r[1] = 1
	if !r.Valid(3, Hybrid) {
		t.Fatal("legal pair")
	}
	r[2] = 1
	if r.Valid(3, Hybrid) {
		t.Fatal("orientation")
	}
}

func TestDesign(t *testing.T) {
	rng := rand.New(rand.NewPCG(16, 512))
	for _, k := range []int{1, 2, 3, 7, 32, 65, 127, 128} {
		for _, m := range []int{1, 63, 64, 65, 255} {
			a := make([]int8, m*k)
			for i := range a {
				a[i] = int8(rng.IntN(2))
			}
			for i := range m {
				a[i*k] = 1
			}
			recipes, e := Design(a, m, k)
			if e != nil {
				t.Fatal(e)
			}
			same, e := Design(a, m, k)
			if e != nil || same != recipes {
				t.Fatal("order drift")
			}
			for j, r := range recipes {
				single, e := DesignOne(a, m, k, j)
				if e != nil || single != r {
					t.Fatal("solo search drift", k, m, j, e)
				}
				if !r.Valid(k, j) {
					t.Fatal("invalid pair", k, m, j)
				}
				if j == Tree && r.Trees() != k-1 {
					t.Fatal("incomplete tree")
				}
				if j == Center && !r.Flipped(0) {
					t.Fatal("missing majority")
				}
				if j == Positive || j == Center {
					for i := range r.Count() {
						x, y := r.Pair(i)
						if x >= y {
							t.Fatal("difference")
						}
					}
				}
			}
		}
	}
	for _, id := range []int{-1, Choices} {
		if _, e := DesignOne([]int8{1}, 1, 1, id); e == nil {
			t.Fatal("accepted invalid recipe kind")
		}
	}
	if _, e := Design([]int8{-1}, 1, 1); e == nil {
		t.Fatal("non-binary")
	}
	if _, e := Design([]int8{1}, 1, 2); e == nil {
		t.Fatal("invalid size")
	}
}
