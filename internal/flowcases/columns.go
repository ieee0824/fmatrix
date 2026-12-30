package flowcases

import "slices"

type column struct {
	rows []uint32
	runs []run
}

type run struct {
	coef int64
	end  int
}

// Rows in a coefficient bucket are kept in ascending order. One product
// supplies the whole bucket. The temporary map is never read by Mul.
func (p *Plan) packColumns(a []int64, difference bool) {
	count := p.k
	if difference {
		count += 1 + (p.k-1)/4
	}
	p.cols = make([]column, count)
	ids := make([]int, p.m)
	byValue := make(map[int64]int)
	for j := range p.cols {
		clear(byValue)
		var runs []run
		first, last := j, j+1
		if j >= p.k {
			first = 4 * (j - p.k)
			last = min(first+4, p.k)
		}
		for i := range p.m {
			row := a[i*p.k:][:p.k]
			v := row[first]
			for _, w := range row[first+1 : last] {
				v += w
			}
			if v == 0 {
				ids[i] = 0
				continue
			}
			id := byValue[v]
			if id == 0 {
				runs = append(runs, run{coef: v})
				id = len(runs)
				byValue[v] = id
			}
			runs[id-1].end++
			ids[i] = id
		}
		// Counts become write positions, then exclusive ends.
		total := 0
		for i, r := range runs {
			runs[i].end = total
			total += r.end
		}
		rows := make([]uint32, total)
		for i, id := range ids {
			if id != 0 {
				r := &runs[id-1]
				rows[r.end] = uint32(i)
				r.end++
			}
		}
		p.cols[j] = column{rows, slices.Clone(runs)}
	}
}

func scale(c, x int64) int64 {
	switch c {
	case 1:
		return x
	case -1:
		return -x
	default:
		return c * x
	}
}

func (c *column) scatter(y []int64, n int, x int64) {
	start := 0
	for _, r := range c.runs {
		v := scale(r.coef, x)
		rows := c.rows[start:r.end]
		start = r.end
		if v == 0 {
			continue
		}
		if n == 1 {
			for _, row := range rows {
				y[row] += v
			}
		} else {
			for _, row := range rows {
				y[int(row)*n] += v
			}
		}
	}
}

func (p *Plan) csc(y, x []int64, n int) {
	clear(y)
	if n == 1 {
		for j, v := range x {
			if v != 0 {
				p.cols[j].scatter(y, 1, v)
			}
		}
		return
	}
	for j := range p.cols {
		c := &p.cols[j]
		b := x[j*n:][:n]
		if n != 4 {
			for t, v := range b {
				if v != 0 {
					c.scatter(y[t:], n, v)
				}
			}
			continue
		}
		if b[0]|b[1]|b[2]|b[3] == 0 {
			continue
		}
		start := 0
		for _, r := range c.runs {
			u, v := scale(r.coef, b[0]), scale(r.coef, b[1])
			w, z := scale(r.coef, b[2]), scale(r.coef, b[3])
			for _, i := range c.rows[start:r.end] {
				dst := y[4*int(i):][:4]
				dst[0] += u
				dst[1] += v
				dst[2] += w
				dst[3] += z
			}
			start = r.end
		}
	}
}

// For a common t, evaluate t*sum(A_j) + sum((x_j-t)*A_j).
// The saved visits are sum_{x_j=t} nnz(A_j) minus nnz(sum(A_j)) for
// nonzero t. Maximize this score with zero first, then in input order.
// The bound concerns visits before dropping products that wrap to zero.
func center(cols []column, sum *column, b *[4]int64) int64 {
	best := len(sum.rows)
	for j := range cols {
		if b[j] == 0 {
			best += len(cols[j].rows)
		}
	}
	var t int64
	for i := range cols {
		v := b[i]
		if v == 0 || v == t {
			continue
		}
		score := 0
		for j := range cols {
			if b[j] == v {
				score += len(cols[j].rows)
			}
		}
		if score > best {
			t, best = v, score
		}
	}
	return t
}

func (p *Plan) difference(y, x []int64, n int) {
	clear(y)
	for j := 0; j < p.k; j += 4 {
		cols := p.cols[j:min(j+4, p.k)]
		sum := &p.cols[p.k+j/4]
		for h := range n {
			var b [4]int64
			for i := range cols {
				b[i] = x[(j+i)*n+h]
			}
			t := center(cols, sum, &b)
			if t != 0 {
				sum.scatter(y[h:], n, t)
			}
			for i := range cols {
				if d := b[i] - t; d != 0 {
					cols[i].scatter(y[h:], n, d)
				}
			}
		}
	}
}
