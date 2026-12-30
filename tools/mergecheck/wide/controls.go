package main

// Counts refer to one independent run. Comparisons, memory operations
// and calls to identify classes are not scalar matrix arithmetic.
type cost struct {
	setup, adds, muls uint64
}

func (c cost) total() uint64 { return c.setup + c.adds + c.muls }

func (c *cost) accumulate(y *int64, coeff, x int64) {
	if coeff == 0 || x == 0 {
		return
	}
	c.adds++
	switch coeff {
	case 1:
		*y += x
	case -1:
		*y -= x
	default:
		*y += coeff * x
		c.muls++
	}
}

type term struct {
	pos   int
	value int64
}

// Ties are broken by the smallest signed value. Each lookup compares
// exact words. The empty set has default zero.
func mode(x []int64) (value int64, distinct int) {
	counts := make(map[int64]int)
	best := 0
	for _, v := range x {
		counts[v]++
		if h := counts[v]; h > best || h == best && v < value {
			best = h
			value = v
		}
	}
	return value, len(counts)
}

// Every nonzero value is grouped exactly. Optionally use opposite
// signs in one group. The first value sets the sign, so there is no
// leading negation and MinInt64 needs no positive signed magnitude.
type group struct {
	weight  int64
	members []int
}

func groups(x []int64, signed bool) []group {
	var out []group
	seen := make(map[uint64]int)
	for k, w := range x {
		if w == 0 {
			continue
		}
		id := uint64(w)
		if signed && w < 0 {
			id = -id
		}
		j, ok := seen[id]
		if !ok {
			j = len(out)
			seen[id] = j
			out = append(out, group{weight: w})
		}
		out[j].members = append(out[j].members, k)
	}
	return out
}

func groupedDot(x []int64, stride int, weights []int64, g []group, c *cost) int64 {
	var y int64
	started := false
	for _, q := range g {
		v := x[q.members[0]*stride]
		for _, k := range q.members[1:] {
			if weights[k] == q.weight {
				v += x[k*stride]
			} else {
				v -= x[k*stride]
			}
			c.adds++
		}
		if v == 0 {
			continue
		}
		if q.weight != 1 {
			v *= q.weight
			c.muls++
		}
		if started {
			y += v
			c.adds++
		} else {
			y = v
			started = true
		}
	}
	return y
}

// B[k,j] = u[k] + j*v[k] + residual[k,j]. The two small votes are
// only a predictor. Full residuals always make the expansion exact.
type rightModel struct {
	u, v       []int64
	byInner    [][]term
	setup, nnz uint64
}

func predict(b []int64, n int) rightModel {
	q := rightModel{u: make([]int64, n), v: make([]int64, n), byInner: make([][]term, n)}
	for k := range n {
		line := b[k*n : (k+1)*n]
		if n >= 10 {
			var vote [5]int64
			for i := range vote {
				vote[i] = line[2*i+1] - line[2*i]
			}
			q.setup += 5
			q.v[k], _ = mode(vote[:])
			vote[0] = line[0]
			step := q.v[k]
			for i := 1; i < 5; i++ {
				if q.v[k] != 0 {
					vote[i] = line[i] - step
					q.setup++
					if i < 4 {
						step += q.v[k]
						q.setup++
					}
				} else {
					vote[i] = line[i]
				}
			}
			q.u[k], _ = mode(vote[:])
		} else {
			q.u[k], _ = mode(line)
		}
		value := q.u[k]
		for j, x := range line {
			if value != x {
				q.byInner[k] = append(q.byInner[k], term{j, x - value})
				q.setup++
				q.nnz++
			}
			if j+1 < n && q.v[k] != 0 {
				value += q.v[k]
				q.setup++
			}
		}
	}
	return q
}

func affine(a []int64, q rightModel, n int) ([]int64, cost) {
	c := cost{setup: q.setup}
	y := make([]int64, n*n)
	g, h := groups(q.u, false), groups(q.v, true)
	for i := range n {
		u := groupedDot(a[i*n:], 1, q.u, g, &c)
		v := groupedDot(a[i*n:], 1, q.v, h, &c)
		row := y[i*n : (i+1)*n]
		for j := range n {
			row[j] = u
			if j+1 < n && v != 0 {
				u += v
				c.adds++
			}
		}
		for k, r := range q.byInner {
			for _, w := range r {
				c.accumulate(&row[w.pos], w.value, a[i*n+k])
			}
		}
	}
	return y, c
}

// A[i,k] = u[k] + v[i]*[k in high] + residual[i,k].
// In a column with more than three values u[k] is zero.
type leftModel struct {
	u, v    []int64
	high    []int
	byInner [][]term
	nnz     uint64
}

func centers(a []int64, n int) leftModel {
	q := leftModel{u: make([]int64, n), v: make([]int64, n), byInner: make([][]term, n)}
	column := make([]int64, n)
	large := make([]bool, n)
	for k := range n {
		for i := range n {
			column[i] = a[i*n+k]
		}
		w, d := mode(column)
		if d <= 3 {
			q.u[k] = w
		} else {
			q.high = append(q.high, k)
			large[k] = true
		}
	}
	for i := range n {
		for j, k := range q.high {
			column[j] = a[i*n+k]
		}
		q.v[i], _ = mode(column[:len(q.high)])
		for k := range n {
			v := q.u[k]
			if large[k] {
				v = q.v[i]
			}
			if x := a[i*n+k]; x != v {
				q.byInner[k] = append(q.byInner[k], term{i, x - v})
				q.nnz++
			}
		}
	}
	return q
}

func baseProduct(q leftModel, b []int64, n int, c *cost) []int64 {
	y := make([]int64, n*n)
	g := groups(q.u, false)
	for j := range n {
		s := groupedDot(b[j:], n, q.u, g, c)
		var h int64
		for r, k := range q.high {
			if r == 0 {
				h = b[k*n+j]
			} else {
				h += b[k*n+j]
				c.adds++
			}
		}
		values := make(map[int64]int64)
		for i, v := range q.v {
			z, ok := values[v]
			if !ok {
				z = s
				c.accumulate(&z, v, h)
				values[v] = z
			}
			y[i*n+j] = z
		}
	}
	return y
}

func centered(q leftModel, b []int64, n int) ([]int64, cost) {
	c := cost{setup: q.nnz}
	y := baseProduct(q, b, n, &c)
	for k, r := range q.byInner {
		for _, w := range r {
			for j := range n {
				c.accumulate(&y[w.pos*n+j], w.value, b[k*n+j])
			}
		}
	}
	return y, c
}

// For A=L+E and B=R+H, evaluate LB + ER + EH. This partitions the
// product, including the overlap exactly once. Count each nonzero
// pair in EH even if a multiplication reduces to an addition.
func combined(l leftModel, r rightModel, b []int64, n int) ([]int64, cost, uint64) {
	c := cost{setup: l.nnz + r.setup}
	y := baseProduct(l, b, n, &c)
	u, v := make([]int64, n), make([]int64, n)
	var pairs uint64
	for k, col := range l.byInner {
		pairs += uint64(len(col)) * uint64(len(r.byInner[k]))
		for _, a := range col {
			c.accumulate(&u[a.pos], a.value, r.u[k])
			c.accumulate(&v[a.pos], a.value, r.v[k])
			for _, h := range r.byInner[k] {
				x, w := a.value, h.value
				if w == 1 || w == -1 {
					x, w = w, x
				}
				c.accumulate(&y[a.pos*n+h.pos], x, w)
			}
		}
	}
	for i := range n {
		w := u[i]
		for j := range n {
			if w != 0 {
				y[i*n+j] += w
				c.adds++
			}
			if j+1 < n && v[i] != 0 {
				w += v[i]
				c.adds++
			}
		}
	}
	return y, c, pairs
}
