package main

import (
	"fmt"
	"math/bits"
)

func identity(n int) []int {
	v := make([]int, n)
	for j := range v {
		v[j] = j
	}
	return v
}

func gcd(x, y uint64) uint64 {
	for y != 0 {
		x, y = y, x%y
	}
	return x
}

// Controls get exactly the same recovered order. For row-column, divide
// each row by its content only during the column-content calculation.
// The final unscaled row factors remain in the affine coefficients.
func simpleScales(a matrix, order []int, method string, w *prep) []scalar {
	row := make([]uint64, a.rows)
	for i := range row {
		if method == "row-column" {
			for j := range a.cols {
				row[i] = gcd(row[i], mag(a.at(i, j)))
				w.primitiveGCDs++
			}
		}
		if row[i] == 0 {
			row[i] = 1
		}
	}
	c := make([]scalar, a.cols)
	for k, j := range order {
		if method == "ordered" || method == "physical" {
			c[k] = signed(1)
			continue
		}
		var g uint64
		sign := 0
		for i := range a.rows {
			v := a.at(i, j)
			if sign == 0 && v != 0 {
				sign = 1
				if v < 0 {
					sign = -1
				}
			}
			if method == "sign" {
				if sign != 0 {
					break
				}
				continue
			}
			g = gcd(g, mag(v)/row[i])
			w.primitiveGCDs++
		}
		c[k] = withSign(max(g, 1), sign < 0)
	}
	return c
}

func prepare(a matrix, d, damage int, method string) (*plan, prep, error) {
	var w prep
	if !a.valid() {
		return nil, w, fmt.Errorf("expected rectangular signed input with at least 3 columns")
	}
	if method == "direct" {
		return directPlan(a), w, nil
	}
	order := identity(a.cols)
	var err error
	if method != "physical" {
		order, err = orderColumns(a, damage, &w)
		if err != nil {
			return nil, w, err
		}
	}
	var scale []scalar
	switch method {
	case "ordered", "physical", "sign", "column", "row-column":
		scale = simpleScales(a, order, method, &w)
	case "pairs", "five", "all":
		scale, err = inferScales(a, order, d, damage, method, &w)
		if err != nil {
			return nil, w, err
		}
	default:
		return nil, w, fmt.Errorf("unknown method %q", method)
	}
	p, err := tailPlan(a, order, scale, &w)
	return p, w, err
}

type generator uint32

func (g *generator) draw(n int) int {
	*g = *g*1664525 + 1013904223
	return int(*g>>8) % n
}

func (g *generator) permutation(n int) []int {
	v := identity(n)
	for i := n - 1; i > 0; i-- {
		j := g.draw(i + 1)
		v[i], v[j] = v[j], v[i]
	}
	return v
}

func (g *generator) scales(n, width int) []int64 {
	v := make([]int64, n)
	for i := range v {
		v[i] = int64(1 + 2*g.draw(width))
		if g.draw(2) != 0 {
			v[i] = -v[i]
		}
	}
	return v
}

type config struct {
	n, d, damage, rhs int
	seed              uint32
	family            string
}

// Multiplication used by the generator must fit as a signed input cell.
// It is never used to bound an intermediate in the verification path.
func safeProduct(x, y int64) (int64, bool) {
	h, l := bits.Mul64(mag(x), mag(y))
	if h != 0 || l >= 1<<63 {
		return 0, false
	}
	return x * y, true
}

func sample(c config) (matrix, error) {
	n, d, e := c.n, c.d, c.damage
	if n < 6 || n > 4096 || d < 1 || e < 0 || e > (n-2)/16 || d > (n-2-6*e)/4 {
		return matrix{}, fmt.Errorf("use 6<=n<=4096, d>=1, damage>=0, n>=max(4*d+6*damage+2,16*damage+2)")
	}
	if c.family != "scrambled" && c.family != "sidon" {
		return matrix{}, fmt.Errorf("family must be scrambled or sidon")
	}
	g := generator(c.seed)
	perms := make([][]int, d-1)
	for i := range perms {
		perms[i] = g.permutation(n)
	}
	pi, pj := g.permutation(n), g.permutation(n)
	row, col := g.scales(n, 15), g.scales(n, 24)
	l := int64(3 * (2*d - 1))
	k := 4*int64(n)*l + 2
	if c.family == "sidon" {
		for j := range n {
			row[j] = 1
			col[j] = 1 + 2*int64(n)*int64(n)*int64(j) + int64(j)*int64(j)
		}
		k = 4*l*col[n-1] + 2
	}
	a := matrix{n, n, make([]int64, n*n)}
	for r, i := range pi {
		for t, j := range pj {
			core, ok := safeProduct(k, int64(1+n*i+j))
			if !ok || core > 1<<63-1-l {
				return matrix{}, fmt.Errorf("core exceeds int64, reduce n or d")
			}
			if i <= j {
				core += 3
			}
			for _, p := range perms {
				if p[i] <= j {
					core += 6
				}
			}
			v, ok := safeProduct(core, row[i]*col[j])
			if !ok {
				return matrix{}, fmt.Errorf("scaled cell exceeds int64, reduce n or d")
			}
			a.cells[r*n+t] = v
		}
	}
	if e > 0 {
		for j := range n {
			a.cells[(j%2)*n+j] = 0
			for z := 1; z < e; z++ {
				i := 2 + int((uint64(j*7+z)+uint64(c.seed))%uint64(n-2))
				pos := i*n + j
				if a.cells[pos] <= -1<<63+1 {
					return matrix{}, fmt.Errorf("altered cell exceeds int64")
				}
				a.cells[pos] = 1 - a.cells[pos]
			}
		}
	}
	return a, nil
}
