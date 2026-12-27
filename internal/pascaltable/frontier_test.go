package pascaltable

import (
	"math/bits"
	"math/rand/v2"
	"slices"
	"testing"
)

// Independent reference: enumerate staircases, add the lengths of the
// maximal lists minus their literal overlaps, then recursively count
// leaves of the unnormalized Pascal tree. No cell prices or occurrences.
func enumerate(n, k int) map[uint64]uint64 {
	a, b := min(k, n-k), max(k, n-k)
	var ends [32]int
	result := map[uint64]uint64{}
	var visit func(int, int)
	visit = func(i, last int) {
		if i <= a {
			for z := last; z >= i; z-- {
				ends[i] = z
				visit(i+1, z)
			}
			ends[i] = 0
			visit(i+1, 0)
			return
		}
		var count func(int, int) uint64
		count = func(l, w int) uint64 {
			if w == 0 || w == l || ends[min(w, l-w)] >= max(w, l-w) {
				return 1
			}
			return count(l-1, w) + count(l-1, w-1)
		}
		var words uint64
		old := 0
		for j := a; j > 0; j-- {
			z := ends[j]
			if z > old {
				words += choose(z+j, j)
				if old > 0 {
					words -= choose(old+j, j)
				}
				old = z
			}
		}
		r := count(n, k)
		if v, ok := result[r]; !ok || max(words, 1) < v {
			result[r] = max(words, 1)
		}
	}
	visit(1, b)
	return result
}

func TestAllStaircases(t *testing.T) {
	var checked int
	for n := 1; n <= 13; n++ {
		for k := 0; k <= n; k++ {
			want := enumerate(n, k)
			full := Frontier(n, k, ^uint64(0))
			for i, p := range full {
				if !check(n, k, p) || i > 0 && (full[i-1].Runs >= p.Runs || full[i-1].Words <= p.Words) {
					t.Fatal(n, k, i, p)
				}
			}
			best := ^uint64(0)
			for r := uint64(1); r <= choose(n, k); r++ {
				if w := want[r]; w > 0 {
					best = min(best, w)
				}
				if v := At(full, r); v.Words != best {
					t.Fatal(n, k, r, v, best)
				}
				checked++
			}
			for _, r := range []uint64{1, 2, 7, choose(n, k) / 2, choose(n, k)} {
				if r > 0 && At(Frontier(n, k, r), r) != At(full, r) {
					t.Fatal("truncated", n, k, r)
				}
			}
		}
	}
	if checked != 16382 {
		t.Fatal(checked)
	}
}

func TestIndependentColumnProducts(t *testing.T) {
	rng := rand.New(rand.NewPCG(77, 23))
	var plans, rows int
	for n := 1; n <= 12; n++ {
		for k := 0; k <= n; k++ {
			var masks []uint64
			for z := 0; z < 1<<n; z++ {
				if bits.OnesCount(uint(z)) == k {
					masks = append(masks, uint64(z))
				}
			}
			all := Frontier(n, k, uint64(len(masks)))
			for _, point := range all {
				b := make([]int8, 4*n)
				for i := range n {
					b[4*i], b[4*i+1], b[4*i+2], b[4*i+3] = -128, 127, int8(rng.IntN(256)), int8(rng.IntN(256))
				}
				p := Compile(n, k, point)
				if p == nil {
					t.Fatal("compile", n, k, point)
				}
				idx, runs := 0, 0
				ok := p.Visit(func(r Run) bool {
					if r.Count == 0 || r.First != masks[idx] || r.Base+r.Count > point.Words {
						t.Fatal("run", n, k, point, r)
					}
					idx += int(r.Count)
					runs++
					return true
				})
				if !ok || idx != len(masks) || uint64(runs) != point.Runs {
					t.Fatal("visit", n, k, point, runs, idx)
				}
				// Four independent unit-vector inputs per pass. Thus every
				// coefficient is checked, not just one weighted projection.
				for pass := -1; pass < (n+3)/4; pass++ {
					if pass >= 0 {
						clear(b)
						for j := range 4 {
							if col := 4*pass + j; col < n {
								b[4*col+j] = 1
							}
						}
					}
					want := make([]int32, 4*len(masks))
					for i, z := range masks {
						for col := range n {
							if z&(1<<col) == 0 {
								continue
							}
							for lane := range 4 {
								want[4*i+lane] += int32(b[4*col+lane])
							}
						}
					}
					w := make([][4]int16, point.Words+1)
					for i := range w {
						w[i] = [4]int16{30303, -30303, 1, 2}
					}
					dst := make([]int32, len(want)+1)
					for i := range dst {
						dst[i] = -98765
					}
					if !p.Mul4(dst[:len(want)], b, w[:point.Words]) || !slices.Equal(want, dst[:len(want)]) ||
						dst[len(want)] != -98765 || w[point.Words] != [4]int16{30303, -30303, 1, 2} {
						t.Fatal("product", n, k, pass, point)
					}
					for i := range dst {
						dst[i] = -98765
					}
					if !p.MulStack4(dst[:len(want)], b, w[:point.Words]) || !slices.Equal(want, dst[:len(want)]) ||
						dst[len(want)] != -98765 || w[point.Words] != [4]int16{30303, -30303, 1, 2} {
						t.Fatal("stack product", n, k, pass, point)
					}
				}
				plans++
				rows += len(masks)
			}
		}
	}
	t.Log("coefficient plans and rows", plans, rows)
}

func TestFrontierExamples(t *testing.T) {
	for _, r := range []struct {
		n, k        int
		runs, words uint64
	}{
		{20, 7, 8, 22556}, {44, 13, 20, 7479156752}, {8, 3, 15, 6}, {8, 5, 15, 6},
		{63, 31, 1, 916312070471295267}, {63, 63, 1, 1},
	} {
		v := At(Frontier(r.n, r.k, r.runs), r.runs)
		if r.words != v.Words || Compile(r.n, r.k, v) == nil {
			t.Fatal(r, v)
		}
	}
}

func TestFrontierValidation(t *testing.T) {
	for _, s := range [][2]int{{0, 0}, {-1, 0}, {1, -1}, {63, 64}, {64, 1}} {
		if Frontier(s[0], s[1], 123) != nil || Compile(s[0], s[1], Point{}) != nil {
			t.Fatal(s)
		}
	}
	if Frontier(6, 1, 0) != nil || At(nil, 0) != (Point{}) {
		t.Fatal("zero")
	}
	x := At(Frontier(6, 3, 5), 5)
	p := Compile(6, 3, x)
	if p == nil || p.Visit(func(Run) bool { return false }) || p.Visit(nil) || p.Mul4(nil, nil, nil) {
		t.Fatal("invalid storage")
	}
	for i := range 6 {
		y := x
		switch i {
		case 0:
			y.Words++
		case 1:
			y.Runs++
		case 2:
			y.End[0]++
		case 3:
			y.End[2] = 1
		case 4:
			y.End[1] = 4
		case 5:
			y.End[4] = 4
		}
		if Compile(6, 3, y) != nil {
			t.Fatal(i)
		}
	}
}
