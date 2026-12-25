// Package scanbound studies the extra cost of keeping one running output
// in compressed matrix products. It does not replace a production kernel.
package scanbound

// Step counts the initial references at this row and the changes from the
// preceding row. The first row has zero changes.
type Step struct {
	Degree, Drop, Add uint16
}

// Span covers [Lo,Hi]. Starting at Root, visit each arm outwards.
type Span struct{ Lo, Root, Hi int }

type Plan struct {
	Cost  int64
	Spans []Span
}

const Endpoints = -1

// Solve minimizes the number of references, or the number of 16-bit words
// (including all headers) if packed is true. Endpoints forbids interior
// starts. Otherwise charge extra per interior start in the selected units.
// Rows are in their original order. Time and traceback space are linear.
func Solve(rows []Step, packed bool, extra int) Plan {
	p := solve(len(rows), extra, func(i int) Directed { return referenceStep(rows, i, packed) })
	if packed {
		p.Cost += int64(len(rows))
	}
	return p
}

// Directed charges Start at this row. Forward is the cost of reaching
// this row from its predecessor, Backward the reverse. Both are zero at
// index zero. Values need not form a metric.
type Directed struct {
	Start, Forward, Backward uint32
}

func referenceStep(rows []Step, i int, packed bool) Directed {
	row := rows[i]
	d, minus, plus := uint32(row.Degree), uint32(row.Drop), uint32(row.Add)
	if i == 0 && minus+plus != 0 || i > 0 && (plus > d || minus > uint32(rows[i-1].Degree) || uint32(rows[i-1].Degree)-minus+plus != d) {
		panic("scanbound: inconsistent changes")
	}
	e := minus + plus
	if packed {
		d += 2
		if max(minus, plus) > 255 || minus == 255 && plus == 255 {
			e += 2
		}
	}
	return Directed{d, e, e}
}

// SolveDirected is the two-prefix analogue of Solve for asymmetric costs.
// The same interior policy applies. Complexity is linear in the row count.
func SolveDirected(rows []Directed, extra int) Plan {
	return solve(len(rows), extra, func(i int) Directed { return rows[i] })
}

func solve(n, extra int, at func(int) Directed) Plan {
	if n > 65536 || extra < Endpoints || extra > 1<<30 {
		panic("scanbound: invalid row count or surcharge")
	}
	type state struct {
		cost     int64
		lo, root int
	}
	const infinity = 1 << 60
	left, right, inside := state{cost: infinity}, state{cost: infinity}, state{cost: infinity}
	path, roots := make([]int, n), make([]int, n)
	var total, f, b int64
	for i := range n {
		r := at(i)
		if i == 0 && (r.Forward|r.Backward) != 0 {
			panic("scanbound: first row has no incoming edge")
		}
		d := int64(r.Start)
		f += int64(r.Forward)
		b += int64(r.Backward)
		if base := total - f + d; base < left.cost {
			left = state{base, i, i}
		}
		// The right endpoint i contributes f regardless of the root u.
		// To root at u, add b[u]+start[u]-f[u] to the best prefix
		// ending before l, with b[l] already subtracted.
		base := total - b
		root := right.cost + b + d - f
		best := left
		if root < best.cost {
			best = state{root, right.lo, i}
		}
		if inside.cost < best.cost {
			best = inside
		}
		path[i], roots[i] = best.lo, best.root
		total = best.cost + f
		// Store u=i only after this query and before admitting l=i.
		if extra != Endpoints && root+int64(extra) < inside.cost {
			inside = state{root + int64(extra), right.lo, i}
		}
		if base < right.cost {
			right = state{base, i, i}
		}
	}
	var spans []Span
	for i := n - 1; i >= 0; i = path[i] - 1 {
		spans = append(spans, Span{path[i], roots[i], i})
	}
	for i, j := 0, len(spans)-1; i < j; i, j = i+1, j-1 {
		spans[i], spans[j] = spans[j], spans[i]
	}
	return Plan{total, spans}
}
