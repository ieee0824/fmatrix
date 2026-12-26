//go:build !armprobe || colorprobe

package indexpanel

import "math/bits"

// Completion describes only the bounded one-per-group search. Exhausting
// its domain cannot exclude groups with two or more entries per row.
type Completion struct {
	Status                  string
	Vertices, Colors, Steps int
}

const DefaultBudget = 4096

func (x vector) has(i int) bool { return x[i/64]&(1<<(i%64)) != 0 }
func (x vector) overlaps(y vector) bool {
	return (x[0]&y[0])|(x[1]&y[1])|(x[2]&y[2])|(x[3]&y[3]) != 0
}

func (x vector) count() int {
	return bits.OnesCount64(x[0]) + bits.OnesCount64(x[1]) + bits.OnesCount64(x[2]) + bits.OnesCount64(x[3])
}

type coloring struct {
	neighbors     []vector
	width, degree []int
	owner         []int // -1 for an unassigned vertex
	members       []vector
	used          []int
	steps, limit  int
	cut           bool
}

func (c *coloring) place(v, j int) {
	c.owner[v] = j
	c.members[j].set(v)
	c.used[j] += c.width[v]
}

func (c *coloring) possible(v, j int) bool {
	return c.used[j]+c.width[v] <= 16 && !c.neighbors[v].overlaps(c.members[j])
}

func (c *coloring) solve(left int) bool {
	if left == 0 {
		return true
	}
	v, best := -1, len(c.members)+1
	for w, x := range c.owner {
		if x != -1 {
			continue
		}
		n := 0
		for j := range c.members {
			if c.possible(w, j) {
				n++
			}
			if n > best {
				break
			}
		}
		if n == 0 {
			return false
		}
		if n < best || n == best && c.degree[w] > c.degree[v] {
			v, best = w, n
		}
	}
	for j := range c.members {
		if !c.possible(v, j) {
			continue
		}
		if c.steps >= c.limit {
			c.cut = true
			return false
		}
		c.steps++
		c.place(v, j)
		if c.solve(left - 1) {
			return true
		}
		c.owner[v] = -1
		c.members[j][v/64] &^= 1 << (v % 64)
		c.used[j] -= c.width[v]
		if c.cut {
			return false
		}
	}
	return false
}

// A small bit-packed sample can substitute for the dense input. Each
// matrix has exactly one of these two representations.
type observations struct {
	a      []int8
	sample []vector
	m, k   int
}

func (o observations) hits(i int, group atom) int {
	h := 0
	if o.sample != nil {
		x := o.sample[i]
		for _, j := range group.columns {
			h += int((x[j/64] >> (j % 64)) & 1)
		}
		return h
	}
	row := o.a[i*o.k : (i+1)*o.k]
	for _, j := range group.columns {
		h += int(row[j])
	}
	return h
}

func (o observations) equal(groups []atom) bool {
	if o.sample == nil {
		return balanced(o.a, o.m, o.k, groups)
	}
	for i, group := range groups {
		n := o.hits(0, group)
		groups[i].ones = n
		for j := 1; j < o.m; j++ {
			if o.hits(j, group) != n {
				return false
			}
		}
	}
	return true
}

func colorClasses(a []int8, m, k int, g []atom, limit int) ([]atom, Completion) {
	return observations{a: a, m: m, k: k}.complete(g, limit)
}

// Each row is a clique of h vertices. With h colors every such clique
// uses all colors exactly once. Anchor the color names on the first row.
func (o observations) complete(g []atom, limit int) ([]atom, Completion) {
	var info Completion
	var fixed, other []atom
	for i, group := range g {
		if len(group.columns) > 16 {
			info.Status = "width"
			return nil, info
		}
		if o.equal(g[i : i+1]) {
			fixed = append(fixed, g[i])
		} else {
			other = append(other, group)
		}
	}
	n := len(other)
	info.Vertices = n
	if n == 0 {
		info.Status = "balanced"
		return fixed, info
	}
	c := coloring{neighbors: make([]vector, n), width: make([]int, n), degree: make([]int, n), owner: make([]int, n), limit: limit}
	for i, part := range other {
		c.width[i] = len(part.columns)
		c.owner[i] = -1
	}
	var first vector
	for i := range o.m {
		var active vector
		for j, group := range other {
			hits := o.hits(i, group)
			if hits > 1 {
				info.Status = "multiple"
				return nil, info
			}
			if hits == 1 {
				active.set(j)
			}
		}
		if i == 0 {
			first = active
			info.Colors = first.count()
		}
		if active.count() != info.Colors || info.Colors == 0 {
			info.Status = "irregular"
			return nil, info
		}
		for w, b := range active {
			for b != 0 {
				j := 64*w + bits.TrailingZeros64(b)
				for z := range active {
					c.neighbors[j][z] |= active[z]
				}
				b &= b - 1
			}
		}
	}
	c.members = make([]vector, info.Colors)
	c.used = make([]int, info.Colors)
	next := 0
	for j := range other {
		c.neighbors[j][j/64] &^= 1 << (j % 64)
		c.degree[j] = c.neighbors[j].count()
		if first.has(j) {
			c.place(j, next)
			next++
		}
	}
	ok := c.solve(n - info.Colors)
	info.Steps = c.steps
	if !ok {
		info.Status = "impossible"
		if c.cut {
			info.Status = "budget"
		}
		return nil, info
	}
	pieces := make([]atom, info.Colors)
	for i, j := range c.owner {
		pieces[j].columns = append(pieces[j].columns, other[i].columns...)
	}
	all := append(fixed, pieces...)
	if !o.equal(all) {
		info.Status = "invalid"
		return nil, info
	}
	info.Status = "colored"
	return all, info
}

// CompareColored leaves the original controls available. Only if parity
// classes failed the integer check do we attempt the coloring refinement.
func CompareColored(a []int8, m, k, limit int) (Alternatives, Completion, error) {
	z, err := CompareColumns(a, m, k)
	if err != nil || limit < 0 {
		return Alternatives{}, Completion{}, ErrShape
	}
	if z.Balanced {
		return z, Completion{Status: "balanced"}, nil
	}
	g, _, _ := recoverGroups(a, m, k)
	parts, info := colorClasses(a, m, k, g, limit)
	if info.Status == "invalid" || info.Status == "irregular" {
		return Alternatives{}, info, ErrShape
	}
	if info.Status != "colored" {
		return z, info, nil
	}
	bins := arrange(parts)
	cost := int64(66*len(bins)+5*k) + int64((m+31)/32)*16*int64(z.Direct.degree)
	if cost < total(z.Plain4) {
		x := encodeGroups(a, m, k, z.Direct.degree, bins)
		z.Group4 = x
		z.Group8 = &reordered{expand(x.p), x.order}
		z.Changed = true
		z.Smaller = z.Group4
		if total(z.Direct) < total(z.Group4) {
			z.Smaller = z.Direct
		}
	}
	return z, info, nil
}
