// Package rowsum compiles integer matrix products into reusable sums.
// Every distinct nonzero (column, coefficient) is a formal input. An
// addition may combine two disjoint sets of inputs. Subtraction, scaling
// a partial sum and cancellation are outside the optimization model.
package rowsum

// IDs start at one. ID zero always holds the zero vector.
type id uint32
type edge struct{ row, col int }
type relation struct {
	rows, cols int
	edges      []edge // unique incidences with zero-based endpoints
}

type pair struct{ a, b id }

// A sum is named by its position, starting immediately after the inputs.
type circuit struct {
	inputs int
	sums   []pair
	out    []id
	lower  int
}

func start(rows, cols int) circuit {
	return circuit{inputs: cols, out: make([]id, rows)}
}

func (c *circuit) add(a, b id) id {
	if a == 0 {
		return b
	}
	if b == 0 {
		return a
	}
	c.sums = append(c.sums, pair{a, b})
	return id(c.inputs + len(c.sums))
}

// Inline a subprogram over a remapped set of atoms and rows. Several
// different parts can contribute to the same row. Each extra contribution
// has to be charged once, both in the plan and its lower bound.
func (c *circuit) join(p circuit, rows []int, inputs []id) {
	ref := make([]id, 1+p.inputs+len(p.sums))
	copy(ref[1:], inputs)
	for i, e := range p.sums {
		ref[1+p.inputs+i] = c.add(ref[e.a], ref[e.b])
	}
	c.lower += p.lower
	for i, x := range p.out {
		r := rows[i]
		if x != 0 && c.out[r] != 0 {
			c.lower++
		}
		c.out[r] = c.add(c.out[r], ref[x])
	}
}

// Reverse the addition DAG, summing all fan-out contributions. A forward
// circuit with g gates, u used inputs and v nonzero outputs has 2g+v
// outgoing wires. One wire per gate/input is free on reversal.
func (c circuit) transpose() circuit {
	t := start(c.inputs, len(c.out))
	back := make([]id, c.inputs+len(c.sums)+1)
	for i, x := range c.out {
		back[x] = t.add(back[x], id(i+1))
	}
	for k := len(c.sums) - 1; k >= 0; k-- {
		z := back[1+c.inputs+k]
		e := c.sums[k]
		back[e.a] = t.add(back[e.a], z)
		back[e.b] = t.add(back[e.b], z)
	}
	copy(t.out, back[1:])
	t.lower = c.lower + len(c.out) - c.inputs
	return t
}
