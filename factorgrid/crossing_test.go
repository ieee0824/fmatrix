package factorgrid

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func unitSide(n int) ([]int, []uint64) {
	a, b := make([]int, n), make([]uint64, n)
	for i := range n {
		a[i], b[i] = i, 1
	}
	return a, b
}

// Arbitrary non-primitive corners with the same cross ratios.
// Compare whole tables, including repeated rows with different columns.
func TestBothMargins(t *testing.T) {
	rng := rand.New(rand.NewPCG(220, 11))
	for _, a := range []Axis{{2, 2}, {3, 5}, {7, 2}, {5, 7}} {
		r, s := a.Rows, a.Cols
		for _, n := range []int{1, 2, 13, 57, 259} {
			c := newCrossing(n * max(r, s))
			c.a, c.count, c.backward = a, n, true
			data := make([]int64, n*r*s)
			c.d.src = view{data, n * r, s, s, 1}
			c.d.row, c.d.out = unitSide(n * r)
			c.d.col, c.d.in = unitSide(s)
			for p := range n {
				u, v := uint64(2+rng.IntN(3)), uint64(3+rng.IntN(3))
				for h := range r {
					x := uint64(1 + h*(p%3))
					c.out[p*r+h] = divisor{p*r + h, [2]uint64{u, 1}}
					for j := range s {
						y := uint64(1 + j*(p%2))
						c.in[p*s+j] = divisor{j, [2]uint64{1, v}}
						data[(p*r+h)*s+j] = int64((1 + uint64(h*j)) * x * y * u * v)
					}
				}
			}
			cost := c.prices()
			for alpha := range 2 {
				for beta := range 2 {
					st := c.emit(alpha, beta, 1)
					if cost[alpha][beta] != uint64(8*len(st.coeff)+len(st.codes)) {
						t.Fatal("bytes")
					}
					distinct := 0
					for p := range n {
						row := make([]int64, r*s)
						for h := range r {
							for j := range s {
								z := uint64(data[(p*r+h)*s+j])
								if alpha == 1 {
									z /= c.in[p*s+j].div[1]
								}
								if beta == 0 {
									z /= c.out[p*r+h].div[0]
								}
								row[h*s+j] = int64(z)
							}
						}
						get := func(i int) []int64 {
							start := st.index(i) * r * s
							return st.coeff[start : start+r*s]
						}
						if !slices.Equal(row, get(p)) {
							t.Fatal(a, p, alpha, beta)
						}
						first := true
						for i := range p {
							if slices.Equal(get(i), row) {
								first = false
								break
							}
						}
						if first {
							distinct++
						}
					}
					_, want := layoutCost(r*s, n, distinct)
					if want != cost[alpha][beta] {
						t.Fatal("different key partition")
					}
				}
			}
			c.backward = false
			if c.prices()[1][0] != forbidden {
				t.Fatal("nonintegral transition")
			}
		}
	}
}
