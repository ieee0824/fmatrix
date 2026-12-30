package main

// weightedModes returns one mode of (Z_ij - shift_j) per sparse row.
// An untouched label keeps its old frequency. Checking every modified
// label and the highest-ranked untouched label is therefore sufficient.
func weightedModes(rows [][]term, weights []uint64, shift []int64, c *cost) []int64 {
	values := make([]int64, len(shift))
	for j, x := range shift {
		values[j] = -x
		c.ring++
	}
	for _, row := range rows {
		for _, e := range row {
			values = append(values, e.z-shift[e.j])
			c.ring++
			c.terms++
		}
	}
	id, dict := labels(values, c)
	freq := make([]uint64, len(dict))
	for j, w := range weights {
		freq[id[j]] += w
		c.updates++
	}
	keys := make([]uint64, len(freq))
	for i, v := range freq {
		keys[i] = ^v
	}
	rank := order(keys, c)
	tag := make([]int, len(freq))
	out := make([]int64, len(rows))
	start := len(shift)
	for i, row := range rows {
		for k, e := range row {
			x, y, w := id[e.j], id[start+k], weights[e.j]
			freq[x] -= w
			freq[y] += w
			tag[x], tag[y] = i+1, i+1
			c.updates += 2
			c.terms++
		}
		best := -1
		consider := func(j int) {
			c.probes++
			if best < 0 || freq[j] > freq[best] || freq[j] == freq[best] && j < best {
				best = j
			}
		}
		for k, e := range row {
			consider(id[e.j])
			consider(id[start+k])
			c.terms++
		}
		for _, j := range rank {
			c.probes++
			if tag[j] != i+1 {
				consider(j)
				break
			}
		}
		out[i] = dict[best]
		for k, e := range row {
			x, y, w := id[e.j], id[start+k], weights[e.j]
			freq[x] += w
			freq[y] -= w
			c.updates += 2
			c.terms++
		}
		start += len(row)
	}
	return out
}

type result struct {
	method                  string
	u, v                    []int64
	weight                  uint64
	rowMax, colMax, edgeMax uint64 // common denominator p.total
	work                    cost
}

func (r result) certificate(total uint64) string {
	if r.edgeMax <= (total-1)/2 {
		return "unique"
	}
	if r.edgeMax <= total/2 {
		return "optimal"
	}
	return "open"
}

func offsetIDs(u, v []int64, c *cost) ([]int, []int, int) {
	values := make([]int64, len(u)+len(v))
	copy(values, u)
	for j, x := range v {
		values[len(u)+j] = -x
		c.ring++
	}
	id, dict := labels(values, c)
	return id[:len(u)], id[len(u):], len(dict)
}

// score accounts for implicit zeros without scanning the dense table.
// rowErr and colErr use right and left weights respectively.
func (p *problem) score(r *result) {
	c := &r.work
	x, y, n := offsetIDs(r.u, r.v, c)
	lmass, rmass := make([]uint64, n), make([]uint64, n)
	for i, k := range x {
		lmass[k] += p.left[i]
		c.updates++
	}
	for j, k := range y {
		rmass[k] += p.right[j]
		c.updates++
	}
	rowErr, colErr := make([]uint64, len(x)), make([]uint64, len(y))
	for i, k := range x {
		rowErr[i] = p.r - rmass[k]
	}
	for j, k := range y {
		colErr[j] = p.l - lmass[k]
	}
	for i, row := range p.rows {
		for _, e := range row {
			j := e.j
			c.terms++
			if x[i] == y[j] {
				// The implicit zero would have matched; this entry cannot.
				rowErr[i] += p.right[j]
				colErr[j] += p.left[i]
			} else {
				c.ring++
				if e.z == r.u[i]+r.v[j] {
					rowErr[i] -= p.right[j]
					colErr[j] -= p.left[i]
				}
			}
		}
	}
	for i, h := range rowErr {
		r.weight += p.left[i] * h
		r.rowMax = max(r.rowMax, h*p.l)
	}
	keys := make([]uint64, len(y))
	for j, h := range colErr {
		r.colMax = max(r.colMax, h*p.r)
		keys[j] = ^h
	}
	// Locate the largest column error at an actual disagreement in
	// each row. For missing entries skip contiguous runs of the sole
	// forbidden label. Every extra run skipped costs an explicit term.
	rank := order(keys, c)
	next := make([]int, len(rank))
	for k := len(rank) - 1; k >= 0; k-- {
		next[k] = k + 1
		if k+1 < len(rank) && y[rank[k]] == y[rank[k+1]] {
			next[k] = next[k+1]
		}
	}
	seen := make([]int, len(y))
	for i, row := range p.rows {
		if rowErr[i] == 0 {
			continue
		}
		for _, e := range row {
			j := e.j
			seen[j] = i + 1
			c.terms++
			c.ring++
			if e.z != r.u[i]+r.v[j] {
				r.edgeMax = max(r.edgeMax, rowErr[i]*p.l+colErr[j]*p.r)
			}
		}
		for k := 0; k < len(rank); {
			j := rank[k]
			c.probes++
			if x[i] == y[j] {
				k = next[k]
			} else if seen[j] == i+1 {
				k++
			} else {
				r.edgeMax = max(r.edgeMax, rowErr[i]*p.l+colErr[j]*p.r)
				break
			}
		}
	}
}

// A shortest explicit row can be replicated across all rows in at
// most nnz writes. The mode routine only needs its dense vector once.
func pivot(rows [][]term, shift []int64, c *cost) {
	p := 0
	for i, row := range rows {
		c.probes++
		if len(row) < len(rows[p]) {
			p = i
		}
	}
	for _, e := range rows[p] {
		shift[e.j] = e.z
		c.terms++
	}
}

// With both offsets zero the stored support is the disagreement
// graph itself. No label sorting is necessary to certify this control.
func (p *problem) scoreKeep(t *result) {
	rows, cols := make([]uint64, len(p.rows)), make([]uint64, len(p.cols))
	for i, row := range p.rows {
		for _, e := range row {
			rows[i] += p.right[e.j]
			cols[e.j] += p.left[i]
			t.work.updates += 2
			t.work.terms++
		}
		t.weight += rows[i] * p.left[i]
		t.rowMax = max(t.rowMax, rows[i]*p.l)
	}
	for _, v := range cols {
		t.colMax = max(t.colMax, v*p.r)
	}
	for i, row := range p.rows {
		for _, e := range row {
			t.edgeMax = max(t.edgeMax, rows[i]*p.l+cols[e.j]*p.r)
			t.work.terms++
		}
	}
}

func (p *problem) candidate(method string) result {
	t := result{method: method, u: make([]int64, len(p.rows)), v: make([]int64, len(p.cols))}
	switch method {
	case "keep":
		p.scoreKeep(&t)
		return t
	case "rows":
		t.u = weightedModes(p.rows, p.right, t.v, &t.work)
	case "columns":
		t.v = weightedModes(p.cols, p.left, t.u, &t.work)
	case "row-anchor", "row-then-column":
		if method == "row-anchor" {
			pivot(p.rows, t.v, &t.work)
		}
		t.u = weightedModes(p.rows, p.right, t.v, &t.work)
		t.v = weightedModes(p.cols, p.left, t.u, &t.work)
	case "column-anchor", "column-then-row":
		if method == "column-anchor" {
			pivot(p.cols, t.u, &t.work)
		}
		t.v = weightedModes(p.cols, p.left, t.u, &t.work)
		t.u = weightedModes(p.rows, p.right, t.v, &t.work)
	default:
		panic("unknown offset method")
	}
	p.score(&t)
	return t
}

var methods = [...]string{"keep", "row-anchor", "column-anchor", "row-then-column"}

func (p *problem) solve() result { return p.choose(false) }

func (p *problem) choose(early bool) result {
	var best result
	var work cost
	for k, method := range methods {
		t := p.candidate(method)
		work.add(t.work)
		if k == 0 || t.weight < best.weight || t.weight == best.weight && t.edgeMax < best.edgeMax {
			best = t
		}
		if early && t.edgeMax <= p.total/2 {
			break
		}
	}
	best.work = work
	return best
}

// balanced adds the missing sweep direction unless a previous result
// is already certified optimal. This controls columns-only and rows-only
// as well as the original four candidates.
func (p *problem) balanced(best result) result {
	if best.edgeMax <= p.total/2 {
		return best
	}
	t := p.candidate("column-then-row")
	work := best.work
	work.add(t.work)
	if t.weight < best.weight || t.weight == best.weight && t.edgeMax < best.edgeMax {
		best = t
	}
	best.work = work
	return best
}

// emit streams nonzero residuals. Only the selected representation
// needs this step; scoring a candidate never writes all its outliers.
func (p *problem) emit(r result, send func(entry)) cost {
	var c cost
	if r.method == "keep" {
		for i, row := range p.rows {
			for _, e := range row {
				send(entry{i, e.j, e.z})
				c.terms++
			}
		}
		return c
	}
	x, y, n := offsetIDs(r.u, r.v, &c)
	at := make([]int, n+1)
	for _, key := range y {
		at[key+1]++
		c.updates++
	}
	for k := range n {
		at[k+1] += at[k]
	}
	cursor := append([]int(nil), at[:n]...)
	list := make([]int, len(y))
	for j, key := range y {
		list[cursor[key]] = j
		cursor[key]++
		c.placements++
	}
	seen, data := make([]int, len(y)), make([]int64, len(y))
	for i, row := range p.rows {
		for _, e := range row {
			c.terms++
			if x[i] == y[e.j] {
				send(entry{i, e.j, e.z})
			} else {
				seen[e.j], data[e.j] = i+1, e.z
			}
		}
		for _, part := range [][]int{list[:at[x[i]]], list[at[x[i]+1]:]} {
			for _, j := range part {
				var z int64
				if seen[j] == i+1 {
					z = data[j]
				}
				z -= r.u[i] + r.v[j]
				c.ring += 2
				c.probes++
				if z != 0 {
					send(entry{i, j, z})
				}
			}
		}
	}
	return c
}
