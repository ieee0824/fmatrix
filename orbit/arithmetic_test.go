package orbit

import (
	"math/rand/v2"
	"slices"
	"testing"
)

// All-pairs oracle. A group offset counts as one product, modelled
// here by physically adding a zero row to that group. Shortest
// bottleneck paths give the threshold components of the graph.
func arithmeticOpt(a []int64, m, n int, group []int, g int, noSigns bool) int {
	b := append(slices.Clone(a), make([]int64, n*g)...)
	labels := slices.Clone(group)
	if g > 1 {
		for j := range g {
			labels = append(labels, j)
		}
	}
	d := make([][]int, n+1)
	for i := range d {
		d[i] = make([]int, n+1)
		for j := 0; j < i; j++ {
			price := 2 * oracleCost(b, n, labels, g, i, j, noSigns)
			if j > 0 {
				price++
			}
			d[i][j] = price
			d[j][i] = price
		}
	}
	for k := range d {
		for i := range d {
			for j := range d {
				d[i][j] = min(d[i][j], max(d[i][k], d[k][j]))
			}
		}
	}
	// Each vertex pays the first threshold at which it reaches
	// an earlier vertex. The sum equals the MST cost by integration.
	total := 0
	for i := 1; i <= n; i++ {
		total += slices.Min(d[i][:i])
	}
	return total
}

func TestArithmeticMST(t *testing.T) {
	r := rand.New(rand.NewPCG(81, 997))
	for trial := range 128 {
		m, n := 1+r.IntN(17), 1+r.IntN(13)
		if trial%13 == 0 {
			m = 27
			n = 23
		}
		g := r.IntN(min(5, m+1))
		var labels []int
		if g > 1 {
			labels = r.Perm(m)
			for j := range labels {
				labels[j] %= g
			}
		}
		a := make([]int64, m*n)
		for i := range a {
			a[i] = randomWord(r)
		}
		if trial%7 == 0 {
			clear(a)
		}
		if trial%5 == 0 {
			for i := range m {
				a[i*n] = 0
			}
		}
		nnz := 0
		for _, v := range a {
			if v != 0 {
				nnz++
			}
		}
		no := trial%3 == 1
		minCost := arithmeticOpt(a, m, n, labels, g, no)
		for _, mode := range []Search{Exact, Complete, Neighbors, Refit} {
			opt := Options{Search: mode, Seed: uint64(trial), NoSigns: no, Objective: Arithmetic}
			p, e := CompileGroups(a, m, n, labels, g, opt)
			if e != nil {
				t.Fatal(e)
			}
			s := p.Stats()
			products, adds := p.Operations()
			if s.Price != products+adds || s.Price < minCost || s.Price > s.SearchWeight ||
				s.SearchWeight > 2*nnz || mode == Exact && s.Price != minCost ||
				(mode == Refit || mode == Exact) && s.Price != s.SearchWeight {
				t.Fatal("arithmetic", trial, mode, minCost, s)
			}
			for _, width := range []int{1, 4} {
				x := make([]int64, n*width)
				for j := range x {
					x[j] = randomWord(r)
				}
				want := oracleAx(a, x, m, n, width)
				y := make([]int64, len(want))
				work := make([]int64, p.WorkLen(width))
				if err := p.Mul(y, x, width, work); err != nil || !slices.Equal(y, want) {
					t.Fatal("product", trial, mode, err)
				}
			}
		}
	}
}

// A zero residual alone does not bound the products: each offset
// also consumes one. Allow one group per row so this is visible.
func TestOffsetCost(t *testing.T) {
	const m, n = 128, 128
	labels := make([]int, m)
	a := make([]int64, m*n)
	for i := range m {
		labels[i] = i
		for j := range n {
			a[i*n+j] = int64(2*i + 1)
		}
	}
	for _, criterion := range []Objective{Residual, Arithmetic} {
		p, e := CompileGroups(a, m, n, labels, m, Options{Objective: criterion, Search: Exact})
		if e != nil {
			t.Fatal(e)
		}
		s := p.Stats()
		products, adds := p.Operations()
		if criterion == Residual {
			if s.Residuals != 0 || s.Offsets != m*n || products+adds != 32768 {
				t.Fatal(s, products, adds)
			}
		} else {
			if s.Residuals != m || s.Offsets != 0 || products+adds != 383 {
				t.Fatal(s, products, adds)
			}
		}
		v := make([]int64, n)
		for j := range v {
			v[j] = int64(5*j - 89)
		}
		want := oracleAx(a, v, m, n, 1)
		if err := p.Mul(v, v, 1, make([]int64, p.WorkLen(1))); err != nil || !slices.Equal(want, v) {
			t.Fatal(err, s)
		}
	}
}
