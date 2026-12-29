package main

import (
	"fmatrix/internal/single"
	"testing"
)

func TestRecipes(t *testing.T) {
	defer single.Start()()
	for _, s := range []spec{{"cross", 4, 0}, {"noise", 8, 0}, {"shuffled", 8, 0}, {"kron", 8, 0}, {"row", 8, 0}, {"column", 8, 0}, {"separable", 8, 0}, {"joined", 4, 3}} {
		f := s.make()
		if !f.exact64 {
			t.Fatal("small inputs cannot overflow", s)
		}
		for _, n := range []int{1, 4} {
			calls := map[string]int{}
			for _, q := range products(f, n) {
				q.Run()
				calls[q.Name]++
			}
			if len(calls) != len(recipes(f))+1+calls["blas"] || calls["duplicate"] != 1 || calls["mixed"] != 1 {
				t.Fatal("roster", s, calls)
			}
			for _, v := range calls {
				if v != 1 {
					t.Fatal("duplicate method", s, calls)
				}
			}
		}
		for _, q := range setup(f) {
			q.Run()
		}
	}
}

func TestShapeAndZeros(t *testing.T) {
	names := make(map[string]bool)
	for _, s := range roster() {
		if names[s.name()] || s.b%4 != 0 || s.dim()%s.b != 0 {
			t.Fatal(s)
		}
		names[s.name()] = true
	}
	// Entire first block row is empty. Handle explicit overwrites
	// even after the user has put arbitrary data into the output.
	f := spec{"row", 8, 0}.make()
	clear(f.data[:f.m*f.b])
	for _, w := range []int{1, 4} {
		q := queries(f, w)
		for _, r := range recipes(f) {
			q.method(r.name, r.compile(f)).Run()
		}
	}
}
