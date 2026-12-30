package main

import (
	"fmatrix/productgrid"
	"fmt"
	"math/rand/v2"
	"slices"
)

// Each input has independent physical row and column labels. Only
// the two methods marked as oracles are given the small factors.
type gridSpec struct {
	family  string
	factors []productgrid.Axis
}

func (s gridSpec) order() int {
	m := 1
	for _, a := range s.factors {
		m *= a.Width
	}
	return m
}
func (s gridSpec) name() string { return fmt.Sprintf("%s-%04d", s.family, s.order()) }
func (s gridSpec) symbol() bool { return s.family == "symbol" }
func gridCases() []gridSpec {
	var out []gridSpec
	for _, bits := range []int{6, 8, 10, 12} {
		for _, family := range []string{"two", "three", "mixed", "symbol"} {
			if family == "mixed" && bits != 8 && bits != 12 || family == "symbol" && bits == 8 {
				continue
			}
			var a []productgrid.Axis
			for i := range bits {
				q := int64(2)
				switch family {
				case "three":
					q = 3
				case "mixed":
					q = []int64{2, 3, 2, 4}[i%4]
				}
				a = append(a, productgrid.Axis{Width: 2, Delta: q - 1})
			}
			out = append(out, gridSpec{family, a})
		}
	}
	return append(out,
		gridSpec{"unique", shapes(2, 2, 4, 2, 2, 4, 8, 2, 2, 2, 4, 4)},
		gridSpec{"wide", shapes(31, 2, 64, 3)},
		gridSpec{"wide", shapes(64, 2, 64, 3)},
		gridSpec{"ragged", shapes(2, 2, 3, 3, 2, 2, 2, 4, 3, 2, 3, 3)},
		gridSpec{"ragged", shapes(2, 2, 3, 3, 5, 5, 2, 2, 3, 7, 4, 11, 3, 3)},
		gridSpec{"symbol", shapes(2, 2, 2, 2, 2, 2, 3, 2, 3, 2, 3, 2)},
	)
}
func shapes(args ...int) []productgrid.Axis {
	var a []productgrid.Axis
	for i := 0; i < len(args); i += 2 {
		a = append(a, productgrid.Axis{Width: args[i], Delta: int64(args[i+1] - 1)})
	}
	return a
}

type labelScale struct {
	row   int
	scale int64
}
type factorTable struct {
	width int
	a     []int64
}
type gridTruth struct {
	in, out []labelScale
	axes    []factorTable
}

func gridPrimes(n int) []int64 {
	var p []int64
	for v := int64(3); len(p) < n; v += 2 {
		ok := true
		for _, z := range p {
			if z*z > v {
				break
			}
			if v%z == 0 {
				ok = false
				break
			}
		}
		if ok {
			p = append(p, v)
		}
	}
	return p
}
func (s gridSpec) truth() gridTruth {
	m := s.order()
	v := gridTruth{in: make([]labelScale, m), out: make([]labelScale, m)}
	rng := rand.New(rand.NewPCG(173, uint64(m)))
	r, c := rng.Perm(m), rng.Perm(m)
	var primes []int64
	if s.family == "unique" {
		primes = gridPrimes(2 * m)
	}
	for i := range m {
		a, b := 1+rng.Int64N(7), 1+rng.Int64N(7)
		if primes != nil {
			a, b = primes[i], primes[m+i]
		}
		if i%3 == 0 {
			a = -a
		}
		if i%5 == 1 {
			b = -b
		}
		v.out[i] = labelScale{r[i], a}
		v.in[i] = labelScale{c[i], b}
	}
	for h, g := range s.factors {
		w := g.Width
		t := make([]int64, w*w)
		for i := range w {
			for j := range w {
				x := int64(1)
				if i == j {
					x += g.Delta
					if s.symbol() {
						x = int64(2 + i + h)
					}
				}
				t[i*w+j] = x
			}
		}
		if w == 2 && s.symbol() {
			t = slices.Clone([][]int64{{3, 2, 5, 7}, {4, 3, 1, 2}}[h%2])
		}
		v.axes = append(v.axes, factorTable{w, t})
	}
	return v
}

// Generate a dense matrix by extending each row with one coordinate
// at a time. The reference multiplies this dense matrix directly.
func (s gridSpec) input(v gridTruth) hiddenInput {
	m := s.order()
	matrix, row := make([]int64, m*m), make([]int64, m)
	var height int64
	for i, o := range v.out {
		step := 1
		row[0] = 1
		for _, t := range v.axes {
			u := (i / step) % t.width
			for j := t.width - 1; j >= 0; j-- {
				value := t.a[u*t.width+j]
				for k := range step {
					if row[k] <= 0 || row[k] > (1<<53)/value {
						panic("kernel overflow")
					}
					row[j*step+k] = value * row[k]
				}
			}
			step *= t.width
		}
		var sum int64
		for j, p := range v.in {
			scale := o.scale * p.scale
			z := max(scale, -scale)
			if z <= 0 || row[j] > ((1<<53)-sum)/z {
				panic("even unit inputs exceed FP64")
			}
			sum += row[j] * z
			matrix[o.row*m+p.row] = row[j] * scale
		}
		height = max(height, sum)
	}
	b := min(int64(127), (1<<53)/height)
	return hiddenInput{fixture{spec{group: s.family}, m, matrix, true}, height, b}
}
