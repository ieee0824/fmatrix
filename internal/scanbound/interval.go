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
	if len(rows) > 65536 || extra < Endpoints || extra > 1<<30 {
		panic("scanbound: invalid row count or surcharge")
	}
	type state struct {
		cost     int64
		lo, root int
	}
	const infinity = 1 << 60
	left, right, inside := state{cost: infinity}, state{cost: infinity}, state{cost: infinity}
	path := make([]int, len(rows))
	roots := make([]int, len(rows))
	var fee, total, edge int64
	if packed {
		fee = 2
	}
	for i, row := range rows {
		d, minus, plus := int64(row.Degree), int64(row.Drop), int64(row.Add)
		if i == 0 && minus+plus != 0 || i > 0 && (plus > d || int64(rows[i-1].Degree)-minus+plus != d) {
			panic("scanbound: inconsistent changes")
		}
		edge += minus + plus
		if packed && (max(minus, plus) > 255 || minus == 255 && plus == 255) {
			edge += 2
		}
		// For an interval [l,i] strip off the common cost edge[i]+fee.
		// left already includes degree[l]. right pays degree[i] at the end.
		// inside has a strict interior root and is updated only for i+1.
		base := total - edge
		if base+d < left.cost {
			left = state{base + d, i, i}
		}
		best := left
		if right.cost+d < best.cost {
			best = state{right.cost + d, right.lo, i}
		}
		if inside.cost < best.cost {
			best = inside
		}
		path[i], roots[i] = best.lo, best.root
		total = best.cost + edge + fee

		// Before inserting l=i, right represents exactly l<i.
		if extra != Endpoints && right.cost+d+int64(extra) < inside.cost {
			inside = state{right.cost + d + int64(extra), right.lo, i}
		}
		if base < right.cost {
			right = state{base, i, i}
		}
	}
	if packed {
		total += int64(len(rows))
	}
	var spans []Span
	for i := len(rows) - 1; i >= 0; i = path[i] - 1 {
		spans = append(spans, Span{path[i], roots[i], i})
	}
	for i, j := 0, len(spans)-1; i < j; i, j = i+1, j-1 {
		spans[i], spans[j] = spans[j], spans[i]
	}
	return Plan{total, spans}
}
