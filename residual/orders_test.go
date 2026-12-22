package residual

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func TestOrderCounts(t *testing.T) {
	// Independently form every subset sum and sort by its value. Reject
	// ties and duplicates, including across coordinate permutations.
	for d := 1; d <= maxClasses; d++ {
		seen := make(map[orderKey]bool)
		b := box{count: orderCount[d], dim: d, rep: []int{0, 1, 2, 3, 4}[:d]}
		b.visit(func(w []int64) bool {
			var sum [1 << maxClasses]int
			var key orderKey
			sz := 1 << d
			for i := range sz {
				key[i] = uint8(i)
				for j, x := range w {
					if i&(1<<j) != 0 {
						sum[i] += int(x)
					}
				}
			}
			slices.SortFunc(key[:sz], func(x, y uint8) int { return sum[x] - sum[y] })
			for i := 1; i < sz; i++ {
				if sum[key[i]] <= sum[key[i-1]] {
					t.Fatalf("tie %v", w)
				}
			}
			if seen[key] {
				t.Fatalf("duplicate %v", w)
			}
			seen[key] = true
			return false
		})
		if len(seen) != orderCount[d] {
			t.Fatal(d, len(seen))
		}
		t.Logf("%d classes, %d sorted, %d directions", d, len(sortedOrders[d]()), len(seen))
	}
}

// Columns can differ numerically and still induce identical labels on
// all edges. Supplement the two features with full-rank columns whose
// contribution is constant across feasible trees.
func TestWideProjection(t *testing.T) {
	const k = 133
	a, b := make([]float32, 4*k), make([]float32, k*4)
	for i := range 4 {
		for j := range k {
			u := float32(1 + 2*(i>>1) + 4*j)
			if j >= 86 {
				u = float32(1 + 2*(i&1) + 4*j)
			}
			if j >= 129 {
				u = float32(i + 1)
				if j-129 == i {
					u += 8
				}
			}
			a[i*k+j] = u
			b[j*4+i] = u
		}
	}
	p, c, err := Optimize(a, b, 4, k, 4, Search{ExactLimit: 2})
	if err != nil {
		t.Fatal(err)
	}
	want := int64(43*17 + 4*16)
	if !c.Optimal || c.OrderClasses != 2 || c.WeightsTried != 2 || c.Score != want || c.LowerBound != 43*16+4*16 {
		t.Fatal(c)
	}
	bruteBest, _ := brute(a, b, 4, k, 4, Search{})
	if c.Score != bruteBest {
		t.Fatal(c, bruteBest)
	}
	checkPlan(t, p, a, b, true)
}

func TestProjectedMinima(t *testing.T) {
	rng := rand.New(rand.NewPCG(99, 0x21))
	for trial := range 130 {
		// Only one side need have a small number of classes.
		m, n, k := 2+rng.IntN(2), 2+rng.IntN(2), 6+rng.IntN(14)
		a, b := make([]float32, m*k), make([]float32, k*n)
		for which, x := range [][]float32{a, b} {
			h := m
			if which == 1 {
				h = n
			}
			width := k
			if trial%2 == which {
				width = 2
			}
			data := make([]float32, h*width)
			for j := range data {
				data[j] = float32(rng.IntN(5) - 2)
			}
			for i := range h {
				for t := range k {
					u := data[i*width+t%width]
					if which == 1 {
						x[t*h+i] = u
					} else {
						x[i*k+t] = u
					}
				}
			}
		}
		s := Search{Rows: Graph{Signed: trial%3 == 0, Radius: 1}, Cols: Graph{Signed: trial%5 == 0}, ExactLimit: 2}
		best, _ := brute(a, b, m, k, n, s)
		_, c, err := Optimize(a, b, m, k, n, s)
		if err != nil || !c.Optimal || c.Score != best {
			t.Fatal(trial, c, err, best)
		}
	}
}

func TestProjectionDisabledOnPenalties(t *testing.T) {
	x := []float32{1, 1, 1, 1, 1, 3, 3, 3, 1, 3, 3, 3}
	y := []float32{1, 1, 3, 3, 1, 1, 3, 3, 1, 3, 1, 3}
	p := problem{a: makeGraph(x, 4, 3, false, Graph{}), b: makeGraph(y, 4, 3, true, Graph{}), value: 1}
	b, _ := p.weights(2)
	if b.count != 0 {
		t.Fatal("projection must not ignore value costs")
	}
}
