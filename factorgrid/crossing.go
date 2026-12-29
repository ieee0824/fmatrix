package factorgrid

// For the block passing through a boundary label write the
// entries as p(u) g q(z), with p and q primitive. A bit on the
// entire boundary chooses whether the prefix includes g or not.
//
// Before the current axis, index is a column and div is [p(0),p(0)g].
// After this axis, index is a row and div is [g q(0),q(0)].
type divisor struct {
	index int
	div   [2]uint64
}

type crossing struct {
	d        core
	a        Axis
	count    int
	in, out  []divisor // grouped by context, then local digit
	backward bool      // is transition 1 -> 0 integral?
	cat      catalog
}

func newCrossing(n int) *crossing {
	return &crossing{
		in: make([]divisor, n), out: make([]divisor, n),
		cat: catalogWithKeys(n, 2*n),
	}
}

func (c *crossing) value(pos, h, j, from, to int) uint64 {
	s, t := c.in[pos*c.a.Cols+j], c.out[pos*c.a.Rows+h]
	return c.d.at(t.index, s.index) / s.div[from] / t.div[to]
}

// All tables at this axis have the same nonzero cross ratios.
// Without primitivity, a single row no longer suffices, but one
// row AND one column still determine the entire table. Their union
// occupies fewer words than the two live vectors together.
func (c *crossing) classify(from, to int) int {
	if c.count == 1 {
		c.cat.id[0], c.cat.first[0] = 0, 0
		return 1
	}
	a := c.a
	width := a.Rows + a.Cols - 1
	key := c.cat.keys[:c.count*width]
	same := true
	for pos := range c.count {
		v := key[pos*width : (pos+1)*width]
		for j := range a.Cols {
			v[j] = c.value(pos, 0, j, from, to)
		}
		for h := 1; h < a.Rows; h++ {
			v[a.Cols+h-1] = c.value(pos, h, 0, from, to)
		}
		for j, x := range v {
			if key[j] != x {
				same = false
				break
			}
		}
	}
	return c.cat.group(key, width, same)
}

const forbidden = ^uint64(0)

type transitions [2][2]uint64

func (c *crossing) prices() transitions {
	var cost transitions
	fixedIn, fixedOut := true, true
	for _, s := range c.in[:c.count*c.a.Cols] {
		fixedIn = fixedIn && s.div[0] == s.div[1]
	}
	for _, s := range c.out[:c.count*c.a.Rows] {
		fixedOut = fixedOut && s.div[0] == s.div[1]
	}
	for alpha := range 2 {
		for beta := range 2 {
			switch {
			case alpha == 1 && beta == 0 && !c.backward:
				cost[alpha][beta] = forbidden
			case alpha == 1 && fixedIn:
				cost[alpha][beta] = cost[0][beta]
			case beta == 1 && fixedOut:
				cost[alpha][beta] = cost[alpha][0]
			default:
				u := c.classify(alpha, beta)
				_, cost[alpha][beta] = layoutCost(c.a.Rows*c.a.Cols, c.count, u)
			}
		}
	}
	return cost
}

// Allocate only the winning representation. An unshared stage
// keeps its input order, even if some of its tables are equal.
func (c *crossing) emit(from, to, suffix int) stage {
	if from == 1 && to == 0 && !c.backward {
		panic("infeasible direction")
	}
	a := c.a
	u := c.classify(from, to)
	mode, _ := layoutCost(a.Rows*a.Cols, c.count, u)
	t := stage{Axis: a, prefix: c.count / suffix, suffix: suffix, address: addressBook(mode, c.cat.id[:c.count])}
	if mode == 0 {
		u = c.count
	}
	t.coeff = make([]int64, u*a.Rows*a.Cols)
	for i := range u {
		pos := i
		if mode != 0 {
			pos = c.cat.first[i]
		}
		for h := range a.Rows {
			for j := range a.Cols {
				t.coeff[(i*a.Rows+h)*a.Cols+j] = int64(c.value(pos, h, j, from, to))
			}
		}
	}
	return t
}
