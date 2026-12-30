package main

// The fast path uses arithmetic in Z / (2^64). Keep the exact plan (plan.go)
// for auditing signed coefficients and arbitrary precision integer outputs.
type work struct {
	add, mul int64
}

type op struct {
	src int
	mul uint64
}

type circuit struct {
	m, n, vars int
	order      []int
	scale      []uint64
	start      []int
	products   []op
	refs       []int
	inline     []op
	shared     bool
	ops        work
}

// In the shared mode we drop zero terms, bypass +1 products and create one
// product per distinct (source symbol, signed coefficient). Multiplication
// by -1 still counts. The exact signed key includes the high word.
func (p *plan) compile(shared bool) *circuit {
	c := &circuit{m: p.m, n: p.n, vars: p.n, order: p.order,
		start: make([]int, p.m+1), shared: shared}
	if p.scale != nil {
		c.vars = 2*p.n + 1
		c.scale = make([]uint64, p.n)
		c.ops.add = int64(2*p.n - 3)
		for k, s := range p.scale {
			c.scale[k] = s.lo
			if !shared || s != signed(1) {
				c.ops.mul++
			}
		}
	}
	if !shared {
		c.products = make([]op, len(p.terms))
		for j, t := range p.terms {
			c.products[j] = op{t.src, t.c.lo}
		}
		copy(c.start, p.start)
		c.ops.mul += int64(len(c.products))
		c.ops.add += int64(len(c.products) - p.m)
		return c
	}
	index := make(map[term]int)
	for i := range p.m {
		for _, t := range p.terms[p.start[i]:p.start[i+1]] {
			if t.c == (scalar{}) {
				continue
			}
			id := t.src
			if t.c != signed(1) {
				var exists bool
				id, exists = index[t]
				if !exists {
					id = c.vars + len(c.products)
					index[t] = id
					c.products = append(c.products, op{t.src, t.c.lo})
				}
			}
			c.refs = append(c.refs, id)
		}
		c.start[i+1] = len(c.refs)
		if length := c.start[i+1] - c.start[i]; length > 0 {
			c.ops.add += int64(length - 1)
		}
	}
	c.ops.mul += int64(len(c.products))
	return c
}

// Keep only repeated products in scratch. A nonnegative source is an
// unshared multiply. A complemented source is a reference or a +1 copy.
// This changes storage and branches, not the arithmetic count.
func (c *circuit) inlineSingles() *circuit {
	if !c.shared || c.inline != nil {
		panic("inlineSingles expects a full product table")
	}
	count := make([]int, len(c.products))
	for _, id := range c.refs {
		if id >= c.vars {
			count[id-c.vars]++
		}
	}
	t := *c
	t.products = nil
	t.refs = nil
	t.inline = make([]op, len(c.refs))
	for j, num := range count {
		if num >= 2 {
			count[j] = c.vars + len(t.products)
			t.products = append(t.products, c.products[j])
		}
	}
	for i, id := range c.refs {
		if id < c.vars {
			t.inline[i] = op{src: ^id}
		} else if j := id - c.vars; count[j] == 1 {
			t.inline[i] = c.products[j]
		} else {
			t.inline[i] = op{src: ^count[j]}
		}
	}
	return &t
}

func (t op) eval(s []uint64) uint64 {
	if t.src < 0 {
		return s[^t.src]
	}
	return s[t.src] * t.mul
}

// Including input words, excluding output and immutable plan.
func (c *circuit) words() int {
	if c.shared {
		return c.vars + len(c.products)
	}
	return c.vars
}

// s[:n] holds the untouched input. Workspace and output must not alias.
func (c *circuit) apply(dst, s []uint64) {
	n := c.n
	if c.scale != nil {
		for k := n - 1; k >= 0; k-- {
			z := s[c.order[k]]
			if !c.shared || c.scale[k] != 1 {
				z *= c.scale[k]
			}
			if k+1 < n {
				z += s[n+k+1]
			}
			s[n+k] = z
		}
		t := s[n+1]
		for _, z := range s[n+2 : 2*n] {
			t += z
		}
		s[2*n] = t
	}
	if !c.shared {
		for i := range c.m {
			row := c.products[c.start[i]:c.start[i+1]]
			v := s[row[0].src] * row[0].mul
			for _, t := range row[1:] {
				v += s[t.src] * t.mul
			}
			dst[i] = v
		}
		return
	}
	for i, t := range c.products {
		s[c.vars+i] = s[t.src] * t.mul
	}
	if c.inline != nil {
		for i := range c.m {
			r := c.inline[c.start[i]:c.start[i+1]]
			if len(r) == 0 {
				dst[i] = 0
				continue
			}
			v := r[0].eval(s)
			for _, t := range r[1:] {
				v += t.eval(s)
			}
			dst[i] = v
		}
		return
	}
	for i := range c.m {
		r := c.refs[c.start[i]:c.start[i+1]]
		if len(r) == 0 {
			dst[i] = 0
			continue
		}
		v := s[r[0]]
		for _, j := range r[1:] {
			v += s[j]
		}
		dst[i] = v
	}
}

// A contiguous direct product for benchmarks. Never time the interpreted
// direct plan above as a proxy for a dense contiguous loop.
func denseWord(a matrix, dst, x []uint64) {
	for i := range a.rows {
		row := a.cells[i*a.cols : (i+1)*a.cols]
		v := uint64(row[0]) * x[0]
		for j, z := range row[1:] {
			v += uint64(z) * x[j+1]
		}
		dst[i] = v
	}
}
