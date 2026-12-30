package orbit

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func permutations(x []int, visit func()) {
	var walk func(pos int)
	walk = func(pos int) {
		if pos == len(x) {
			visit()
			return
		}
		for i := pos; i < len(x); i++ {
			x[pos], x[i] = x[i], x[pos]
			walk(pos + 1)
			x[pos], x[i] = x[i], x[pos]
		}
	}
	walk(0)
}

func TestNormalizedDistances(t *testing.T) {
	r := rand.New(rand.NewPCG(23, 108))
	for trial := 0; trial < 84; trial++ {
		m, g := 2+r.IntN(5), trial%3
		if g > 1 {
			m = min(m, 4)
		}
		a := make([]int64, 2*m)
		delta := []int64{randomWord(r), randomWord(r)}
		sign := int64(1 - 2*(trial%2))
		var labels []int
		if g == 2 {
			labels = make([]int, m)
		}
		for j := range m {
			a[2*j] = randomWord(r)
			a[2*j+1] = a[2*j] * sign
			if g > 0 {
				a[2*j+1] += delta[j%g]
				if g > 1 {
					labels[j] = j % g
				}
			}
			if trial%4 != 0 && r.IntN(3) == 0 {
				a[j*2+1] += randomWord(r)
			}
		}
		for _, no := range []bool{false, true} {
			d := oracleCost(a, 2, labels, g, 1, 2, no)
			w := compiler{m: m, n: 2, g: g, labels: labels, opt: Options{NoSigns: no}, a: a}
			w.initFrame()
			for i := range w.order {
				w.order[i] = i
			}
			total, count := 0, 0
			evaluate := func() {
				w.orient()
				h := w.distance(1, 2, false)
				if h < d || h > 0 && d == 0 {
					t.Fatalf("non-canonical distance %d %d", h, d)
				}
				total += h
				count++
			}
			permutations(w.order, func() {
				w.pickPivots()
				if g > 1 && !no {
					permutations(w.order, evaluate)
				} else {
					evaluate()
				}
			})
			factor := 1
			if g > 0 {
				factor = 2
			}
			if !no {
				factor = 2 * factor
				if g == 1 {
					factor = 3
				}
			}
			if total > factor*d*count {
				t.Fatalf("g=%d noSigns=%v A=%v sum=%d D=%d count=%d", g, no, a, total, d, count)
			}
		}
	}
}

// Two columns differing at one row. Exactly two of every m
// permutations per position promote that row to a pivot. The
// average normalized distance is 3-4/m, approaching three.
func TestOneGroupTight(t *testing.T) {
	for m := 3; m <= 8; m++ {
		a := make([]int64, 2*m)
		a[0], a[1] = -int64(m), int64(m)
		for j := 1; j < m; j++ {
			a[2*j], a[2*j+1] = int64(j), int64(j)
		}
		w := compiler{m: m, n: 2, g: 1, a: a}
		w.initFrame()
		for i := range w.order {
			w.order[i] = i
		}
		sum, n := 0, 0
		permutations(w.order, func() {
			w.pickPivots()
			w.orient()
			sum += w.distance(1, 2, false)
			n++
		})
		if sum*m != n*(3*m-4) {
			t.Fatal(m, sum, n)
		}
	}
}

func TestOrderAndPrefix(t *testing.T) {
	rng := rand.New(rand.NewPCG(193, 54))
	for m := 2; m <= 9; m++ {
		const n = 53
		a := make([]int64, m*n)
		for j := range a {
			a[j] = randomWord(rng)
		}
		w := compiler{m: m, n: n, g: 1, a: a, keys: make([]uint64, n+1), tmp: make([]int, n+1)}
		w.initFrame()
		for pass := 0; pass < 5; pass++ {
			w.normalize(rng)
			w.near()
			if w.cols[0] != 0 {
				t.Fatal("unstable tie with virtual zero")
			}
			for j := 0; j < n; j++ {
				u, v := w.cols[j], w.cols[j+1]
				for _, i := range w.order {
					x, y := uint64(w.value(i, u)), uint64(w.value(i, v))
					if x < y {
						break
					}
					if x > y {
						t.Fatal("not lexicographic", m, u, v)
					}
				}
			}
			for k := 1; k <= m; k++ {
				b := make([]int64, 0, k*n)
				for _, i := range w.order[:k] {
					b = append(b, a[i*n:(i+1)*n]...)
				}
				for u := 1; u <= n; u += 5 {
					for v := 0; v < u; v += 7 {
						eq := true
						for _, i := range w.order[:k] {
							if w.value(i, u) != w.value(i, v) {
								eq = false
								break
							}
						}
						if eq != (oracleCost(b, n, nil, 1, u, v, false) == 0) {
							t.Fatal("prefix relation", m, k, u, v)
						}
					}
				}
			}
			before := slices.Clone(w.cols)
			w.near()
			if !slices.Equal(before, w.cols) {
				t.Fatal("nondeterministic order")
			}
		}
	}
}

func TestTwoGroupTight(t *testing.T) {
	// Average over the q equiprobable relative choices for the
	// second group. With t affected rows there, the first decisive
	// sign comes from one of q*q+t rows. A bad sign changes q*q.
	for _, q := range []int{3, 4, 9, 16} {
		size := q*q + 1
		m := size + q
		a := make([]int64, m*2)
		labels := make([]int, m)
		for i := range size {
			a[2*i], a[2*i+1] = int64(i), int64(i)
		}
		for i := size; i < m; i++ {
			labels[i] = 1
		}
		a[2*size], a[2*size+1] = 1, -1
		if oracleCost(a, 2, labels, 2, 1, 2, false) != 1 {
			t.Fatal("expected one disagreement")
		}
		w := compiler{m: m, n: 2, g: 2, a: a, labels: labels}
		w.initFrame()
		for _, anchor := range []int{size, size + 1} {
			w.pivot[0], w.pivot[1] = 0, anchor*2
			tBad := 1
			if anchor == size {
				tBad = q - 1
			}
			count, total := 0, 0
			for j := range m {
				if j == 0 || anchor != size && j > size || anchor == size && j == size {
					continue
				}
				for i := range w.order {
					w.order[i] = i
				}
				w.order[j], w.order[0] = w.order[0], w.order[j]
				w.orient()
				total += w.distance(1, 2, false)
				count++
			}
			if count != q*q+tBad || total != 2*q*q*tBad {
				t.Fatal(q, total, count)
			}
		}
	}
}
