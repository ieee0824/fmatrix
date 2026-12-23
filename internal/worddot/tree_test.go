package worddot

import (
	"math/rand/v2"
	"slices"
	"testing"
)

// A separate oracle enumerates all parent maps, rejects cycles, and
// recomputes lengths from signed integers without using the graph code.
func bruteBits(x []int8, n, h, w int, mode Mode) int {
	var cost [5][5]int
	for c := 1; c <= h; c++ {
		for p := 0; p <= h; p++ {
			cost[c][p] = 1000
			if p == c || p > 0 && (mode == Direct || mode == Anchor && p != 1) {
				continue
			}
			for _, sign := range []int{1, -1} {
				if sign < 0 && mode < Signed {
					continue
				}
				total, factor := 0, 256
				if mode != Dyadic {
					factor = 1
				}
				for base := 0; base < len(x); base += n {
					v := int(x[base+c-1])
					if p > 0 {
						v -= sign * int(x[base+p-1])
					}
					for v%factor != 0 {
						factor /= 2
					}
					total += max(v, -v)
				}
				bits := 0
				for value := total / factor * ((1 << w) - 1); value > 0; value /= 2 {
					bits++
				}
				cost[c][p] = min(cost[c][p], bits)
			}
		}
	}
	best := 1000
	var parent [5]int
	var visit func(int, int)
	visit = func(i, total int) {
		if total >= best {
			return
		}
		if i <= h {
			for p := 0; p <= h; p++ {
				parent[i] = p
				visit(i+1, total+cost[i][p])
			}
			return
		}
		for j := 1; j <= h; j++ {
			u := j
			for range h {
				u = parent[u]
			}
			if u != 0 {
				return
			}
		}
		best = total
	}
	visit(1, 0)
	return best
}

func TestColumnTreeExample(t *testing.T) {
	x := []int8{40, 41, -40, -40, -40, 40, 60, 60, -59}
	a := []int8{-2, 1, -1}
	var g graph
	g.extend(x, 3, 0, 3, 0, 3, Signed)
	// Prim may pick the third column (mass 139) first. Use the
	// explicit example order for the packed word in the derivation.
	var tr tree
	for index, parent := range []int{0, 1, 1} {
		c := g.candidate(index+1, parent, 2, Signed)
		e := c.edge
		b := []int{9, 2, 2}[index]
		e.mask = uint32(1)<<b - 1
		e.shift = uint(tr.width)
		tr.bias -= uint32(e.low) << e.shift
		tr.width += b
		tr.order[index] = e
		tr.count++
	}
	var p uint32
	for i, v := range a {
		p += uint32(v) * tr.encode(x[3*i:])
	}
	var got [3]int32
	tr.decode(got[:], p, false, 0)
	if got != [3]int32{-180, -182, 179} || p+tr.bias != 2108 || tr.width != 13 || g.selectTree(3, 2, Signed).width != 13 {
		t.Fatal(got, p+tr.bias, tr)
	}
}

func TestTreeBitsAndDecode(t *testing.T) {
	r := rand.New(rand.NewPCG(918, 2341))
	fits, wide := 0, 0
	for h := 1; h <= 4; h++ {
		for _, w := range []int{1, 2, 4} {
			for sample := range 180 {
				k := 1 + r.IntN(256)
				if sample%3 == 0 {
					k = 1 + r.IntN(8)
				}
				x := make([]int8, k*h)
				a := make([]int8, k)
				for row := range k {
					a[row] = int8(r.IntN(1<<w) - 1<<(w-1))
					v := int8(r.IntN(256) - 128)
					for j := range h {
						i := row*h + j
						switch sample % 6 {
						case 0:
							x[i] = int8(r.IntN(9) - 4)
						case 1:
							x[i] = v
						case 2:
							x[i] = int8(r.IntN(256) - 128)
						case 3:
							x[i] = int8(r.IntN(16)-8) << 4
						case 4:
							x[i] = int8(r.IntN(3)-1) + v
						case 5:
							if j%2 == 1 {
								x[i] = -v
							}
						}
					}
				}
				want := dense(a, x, 1, k, h)
				for mode := Direct; mode <= Dyadic; mode++ {
					var g graph
					g.extend(x, h, 0, h, 0, k/2, mode)
					prev := g.selectTree(h, w, mode)
					g.extend(x, h, 0, h, k/2, k, mode)
					tr := g.selectTree(h, w, mode)
					best := bruteBits(x, h, h, w, mode)
					if tr.width != best || tr.width < prev.width {
						t.Fatal(sample, h, k, w, mode, tr.width, best, prev.width)
					}
					if tr.width > 32 {
						wide++
						continue
					}
					fits++
					var p uint32
					for row, v := range a {
						p += uint32(v) * tr.encode(x[row*h:])
					}
					got := make([]int32, h)
					tr.decode(got, p, false, 0)
					if !slices.Equal(want, got) {
						t.Fatal(sample, h, k, w, mode, tr, want, got)
					}
					tr.decode(got, p, true, 0)
					for i := range h {
						if got[i] != 2*want[i] {
							t.Fatal("added parent twice")
						}
					}
				}
			}
		}
	}
	t.Log("checked", fits+wide, "trees,", fits, "packed,", wide, "too wide")
	if fits == 0 || wide == 0 {
		t.Fatal(fits, wide)
	}
}
