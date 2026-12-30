// Package cutplan implements exact reference reductions for the integer
// tensor circuit bounds. It materializes small matrices over Z to check
// identities. It is not a fast implementation of the binary zeta circuit.
package cutplan

import "math/big"

// Dimensions are explicit. In particular 0 x n and n x 0 are distinct.
// Only fresh matrices or private elimination buffers may be changed.
type matrix struct {
	rows, cols int
	v          []big.Int
}

func zeros(r, c int) matrix { return matrix{r, c, make([]big.Int, r*c)} }
func eye(n int) matrix {
	a := zeros(n, n)
	for i := range n {
		a.at(i, i).SetInt64(1)
	}
	return a
}
func (a matrix) at(i, j int) *big.Int { return &a.v[i*a.cols+j] }
func (a matrix) equal(b matrix) bool {
	if a.rows != b.rows || a.cols != b.cols {
		return false
	}
	for i := range a.v {
		if a.v[i].Cmp(&b.v[i]) != 0 {
			return false
		}
	}
	return true
}
func (a matrix) tr() matrix {
	b := zeros(a.cols, a.rows)
	for i := range a.rows {
		for j := range a.cols {
			b.at(j, i).Set(a.at(i, j))
		}
	}
	return b
}
func (a matrix) mul(b matrix) matrix {
	if a.cols != b.rows {
		panic("nonconforming product")
	}
	c := zeros(a.rows, b.cols)
	var p big.Int
	for i := range a.rows {
		for k := range a.cols {
			x := a.at(i, k)
			if x.Sign() == 0 {
				continue
			}
			for j := range b.cols {
				v := c.at(i, j)
				v.Add(v, p.Mul(x, b.at(k, j)))
			}
		}
	}
	return c
}
func (a matrix) copyIn(i, j int, b matrix) {
	if i < 0 || j < 0 || i+b.rows > a.rows || j+b.cols > a.cols {
		panic("block out of bounds")
	}
	for r := range b.rows {
		for c := range b.cols {
			a.at(i+r, j+c).Set(b.at(r, c))
		}
	}
}
func (a matrix) sub(i0, i1, j0, j1 int) matrix {
	if i0 < 0 || i1 > a.rows || j0 < 0 || j1 > a.cols {
		panic("block out of bounds")
	}
	b := zeros(i1-i0, j1-j0)
	for i := range b.rows {
		for j := range b.cols {
			b.at(i, j).Set(a.at(i0+i, j0+j))
		}
	}
	return b
}
func (a matrix) top(k int) matrix  { return a.sub(0, k, 0, a.cols) }
func (a matrix) left(k int) matrix { return a.sub(0, a.rows, 0, k) }
func join(a, b matrix) matrix {
	if a.rows != b.rows {
		panic("nonconforming rows")
	}
	c := zeros(a.rows, a.cols+b.cols)
	c.copyIn(0, 0, a)
	c.copyIn(0, a.cols, b)
	return c
}
func direct(a, b matrix) matrix {
	c := zeros(a.rows+b.rows, a.cols+b.cols)
	c.copyIn(0, 0, a)
	c.copyIn(a.rows, a.cols, b)
	return c
}

// An operation on a pair of rows, or one scalar when i==j.
// Its coefficients are immutable once constructed.
type op struct {
	i, j       int
	a, b, c, d big.Int
}

func eliminate(i, j int, x, y *big.Int) (op, op) {
	p, r := op{i: i, j: j}, op{i: i, j: j}
	var g big.Int
	g.GCD(&p.a, &p.b, x, y)
	if g.Sign() == 0 {
		p.a.SetInt64(1)
		p.d.SetInt64(1)
	} else {
		p.c.Neg(p.c.Quo(y, &g))
		p.d.Quo(x, &g)
	}
	r.a.Set(&p.d)
	r.d.Set(&p.a)
	r.b.Neg(&p.b)
	r.c.Neg(&p.c)
	return p, r
}
func (p op) apply(x, y *big.Int) {
	if p.i == p.j {
		x.Mul(x, &p.a)
		return
	}
	var u, v, w big.Int
	u.Add(u.Mul(&p.a, x), w.Mul(&p.b, y))
	v.Add(v.Mul(&p.c, x), w.Mul(&p.d, y))
	x.Set(&u)
	y.Set(&v)
}
func (p op) rows(a matrix) {
	for j := range a.cols {
		p.apply(a.at(p.i, j), a.at(p.j, j))
	}
}
func (p op) right(a matrix) {
	q := op{i: p.i, j: p.j, a: p.a, b: p.c, c: p.b, d: p.d}
	for i := range a.rows {
		q.apply(a.at(i, p.i), a.at(i, p.j))
	}
}

// Return U, U^-1, r such that U A vanishes below the first r rows.
func compressRows(a matrix) (matrix, matrix, int) {
	u, v := eye(a.rows), eye(a.rows)
	d := a.top(a.rows)
	r := 0
	for j := 0; j < a.cols && r < a.rows; j++ {
		for i := r + 1; i < a.rows; i++ {
			if d.at(i, j).Sign() == 0 {
				continue
			}
			p, q := eliminate(r, i, d.at(r, j), d.at(i, j))
			p.rows(d)
			p.rows(u)
			q.right(v)
		}
		if d.at(r, j).Sign() != 0 {
			r++
		}
	}
	return u, v, r
}

// pairLayers gives a 4q-4 layer schedule (one layer for q=1). Each
// coordinate occurs at most once per layer. Read the layers in program order.
func pairLayers(a matrix) [][]op {
	q := a.rows
	if q == 0 || q != a.cols {
		panic("expected positive square order")
	}
	d := a.top(q)
	rev := make([][]op, max(0, 2*q-3))
	for t := range rev {
		for j := 0; j < q-1; j++ {
			i := 2*j + q - 1 - t
			if i <= j || i >= q || d.at(i, j).Sign() == 0 {
				continue
			}
			p, r := eliminate(i-1, i, d.at(i-1, j), d.at(i, j))
			p.rows(d)
			rev[t] = append(rev[t], r)
		}
	}
	// Apply the triangular matrix in place. At i+j, position j is
	// still the input, while position i has already seen its diagonal.
	out := make([][]op, 2*q-1)
	for i := range q {
		for j := range q {
			if i > j {
				if d.at(i, j).Sign() != 0 {
					panic("bad elimination order")
				}
				continue
			}
			p := op{i: i, j: j}
			if i == j {
				p.a.Set(d.at(i, i))
			} else {
				if d.at(i, j).Sign() == 0 {
					continue
				}
				p.a.SetInt64(1)
				p.d.SetInt64(1)
				p.b.Set(d.at(i, j))
			}
			out[i+j] = append(out[i+j], p)
		}
	}
	for i := len(rev) - 1; i >= 0; i-- {
		out = append(out, rev[i])
	}
	return out
}
