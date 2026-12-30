package main

import (
	"fmatrix/internal/single"
	"math/rand/v2"
	"testing"
)

func TestRecipes(t *testing.T) {
	defer single.Start()()
	rng := rand.New(rand.NewPCG(83, 84))
	for trial := range 42 {
		m, k := 1+rng.IntN(40), 1+rng.IntN(9)
		a := make([]int8, m*k)
		for i := range a {
			if trial%4 == 0 {
				a[i] = int8(rng.IntN(256) - 128)
			} else if trial%4 != 1 {
				a[i] = int8(rng.IntN(2))
			}
		}
		d := sample{"small", "smoke", a, m, k, trial%4 != 0}
		for _, n := range []int{1, 3, 4, 16} {
			for _, f := range product(d, n) {
				f.Run()
				if trial < 2 {
					if alloc := testing.AllocsPerRun(5, f.Run); alloc != 0 {
						t.Fatal(f.Name, alloc)
					}
				}
			}
		}
	}
}

func TestCounts(t *testing.T) {
	d := generated()
	if len(d) != 20 || len(schedule(d, "product")) != 60 || len(schedule(d, "setup")) != 6 {
		t.Fatal("cases")
	}
	for _, a := range d {
		if a.group != "rectangles" && a.group != "grid" && a.group != "omission" {
			continue
		}
		p := compile(a, "rowsum")
		if !p.summary.Optimal() {
			t.Fatal(a.name, p.summary)
		}
		switch a.group {
		case "rectangles":
			if p.adds != a.m+a.k/2 || p.summary.JoinAdds != a.m {
				t.Fatal(a.name, p.summary)
			}
		case "omission":
			cost := 3*a.k - 6
			if !a.binary {
				cost += a.k
			}
			if p.adds != cost {
				t.Fatal(a.name, p.summary)
			}
		case "grid":
			q := a.k / 2
			if p.adds != 3*q*q-2*q || p.muls != 2*q*(q-1) {
				t.Fatal(a.name, p.summary)
			}
			v := compile(a, "free")
			if v.adds != p.adds || v.muls != p.muls {
				t.Fatal(a.name, p, v)
			}
		}
	}
}
