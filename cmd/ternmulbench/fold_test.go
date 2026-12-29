//go:build darwin || linux

package main

import (
	"fmatrix/internal/single"
	"slices"
	"testing"
)

func TestFoldMethods(t *testing.T) {
	defer single.Start()()
	if len(foldCases()) != 28 {
		t.Fatal("roster")
	}
	for _, x := range []struct {
		s       shape
		methods int
	}{
		{shape{"first", 16, 128, 2}, 7}, {shape{"edges", 23, 384, 2}, 31}, {shape{"extend", 509, 256, 2}, 4},
	} {
		inp := makeInput(x.s, 2026122807)
		for _, rev := range []bool{false, true} {
			g := folds(inp, rev)
			if len(g) != x.methods {
				t.Fatal("method count", len(g))
			}
			alias := g[len(g)-1]
			if alias.name != "alias" || alias.workAt != -1 || alias.leftAt != 0 || alias.outAt != 0 {
				t.Fatal("alias location")
			}
			for _, e := range g {
				if e.name == "f0_d0" && &e.c[0] != &alias.c[0] {
					t.Fatal("control does not share output")
				}
				if e.left != int64(x.s.m*x.s.k/4) || (e.scratch == 0) != (e.workAt < 0) {
					t.Fatal(e.name, "size")
				}
				e.verify(inp)
				if x.s.m < 25 && testing.AllocsPerRun(6, func() { e.batch(1) }) != 0 {
					t.Fatal(e.name, "heap")
				}
			}
		}
	}
}

func TestFoldVectorTail(t *testing.T) {
	for n := 0; n <= 97; n++ {
		d, z := make([]int32, n+3), make([]int32, n+3)
		w := make([]int32, n+2)
		for i := range d {
			d[i] = 0x7ffffffd
			z[i] = d[i]
		}
		for i := range w {
			w[i] = int32(i - 1)
		}
		foldScalar(z[1:n+1], w[2:])
		foldVector(d[1:n+1], w[2:])
		if !slices.Equal(d, z) {
			t.Fatal(n)
		}
	}
}
