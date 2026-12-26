//go:build !armprobe

package roworder

// AssignmentBounds is a pair of lower bounds on R and L. If there is no
// cycle, Plan attains both. A cycle in this particular assignment does
// not rule out another assignment without cycles.
type AssignmentBounds struct {
	Reads, Relaxed              int64
	Bidirectional, Arcs, Cycles int
	Plan                        Plan
}

// JointAssignment maximizes 2w-1 per chosen transition. Since w is an
// integer and a single alternating path changes the cardinality by at
// most one, the assignment simultaneously maximizes sums of w and w-1.
// It is always acyclic when each useful pair has only one useful direction.
func (g *Graph) JointAssignment() AssignmentBounds {
	m := g.model()
	for i := range m.adj {
		for j := range m.adj[i] {
			m.adj[i][j].gain = 2*m.adj[i][j].gain - 1
		}
	}
	next, _ := m.assignment(false)
	n := len(g.Groups)
	res := AssignmentBounds{Reads: m.total, Relaxed: m.total - int64(n), Bidirectional: len(m.arcs) - len(g.Edges)}
	in := make([]bool, n)
	for _, a := range next {
		if a.gain == 0 {
			continue
		}
		gain := int64((a.gain + 1) / 2)
		res.Reads -= gain
		res.Relaxed -= gain - 1
		res.Arcs++
		in[a.to] = true
	}
	res.Cycles = breakCycles(next)
	if res.Cycles > 0 {
		return res
	}

	res.Plan.Reads = res.Reads
	for _, v := range g.Empty {
		res.Plan.Visits = append(res.Plan.Visits, Visit{Row: v, Start: true})
	}
	for i, skip := range in {
		if skip {
			continue
		}
		for k := i; ; k = next[k].to {
			for j, row := range g.Groups[k].Rows {
				res.Plan.Visits = append(res.Plan.Visits, Visit{Row: row, Start: k == i && j == 0})
			}
			if next[k].gain == 0 {
				break
			}
		}
	}
	return res
}
