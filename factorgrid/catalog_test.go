package factorgrid

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"
)

func TestCatalog(t *testing.T) {
	rng := rand.New(rand.NewPCG(199, 23))
	d := newCatalog(8192)
	for _, b := range []int{2, 3, 7, 11} {
		for step := 1; step <= 11; step++ {
			for kind := range 5 {
				n := step * (kind + 3)
				v := make([]uint64, n*b)
				for i := range n {
					scale := 1 + rng.Uint64N(8)
					for j := range b {
						x := 1 + j + (i%(kind+1))*(j+2)
						if kind == 4 {
							x += rng.IntN(1 << 29)
						}
						v[i/step*b*step+i%step+j*step] = uint64(x) * scale
					}
				}

				u := d.classify(v, b, step)
				if u < 1 || u > n {
					t.Fatal(u)
				}
				for i := range n {
					if d.id[d.first[d.id[i]]] != d.id[i] {
						t.Fatal("representative")
					}
					for j := range i {
						x, y := i/step*b*step+i%step, j/step*b*step+j%step
						same := true
						for k := 1; k < b; k++ {
							s := fraction{v[x+k*step], v[x]}
							if s.cmp(fraction{v[y+k*step], v[y]}) != 0 {
								same = false
								break
							}
						}
						if same != (d.id[i] == d.id[j]) {
							t.Fatal(i, j, b, step)
						}
					}
				}
			}
		}
	}
}
func TestAddress(t *testing.T) {
	for _, x := range []struct{ n, u, mode int }{{1, 1, 0}, {4, 1, -1}, {4, 4, 0}, {80, 79, 0}, {300, 256, 1}, {300, 257, 2}, {80000, 65536, 2}, {80000, 65537, 4}} {
		mode, _ := layoutCost(4, x.n, x.u)
		if mode != x.mode {
			t.Fatal(x, mode)
		}
	}
	for _, mode := range []int{1, 2, 4, 8} {
		ids := []int{0, 1, 2, 3, 4, 5, 255}
		if mode >= 2 {
			ids = append(ids, 256, 65535)
		}
		if mode >= 4 {
			ids = append(ids, 65536, math.MaxInt32)
		}
		if mode == 8 {
			ids = append(ids, math.MaxInt)
		}
		old := slices.Clone(ids)
		a := addressBook(mode, ids)
		clear(ids)
		for i, x := range old {
			if a.index(i) != x {
				t.Fatal(mode, i, x)
			}
		}
	}
}
