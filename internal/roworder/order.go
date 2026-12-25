package roworder

import (
	"slices"
)

// Report separates achievable reference counts from lower bounds. The
// lower bound combines the best certificate separately per component.
type Report struct {
	Plan                                       Plan
	Components, Largest, Cycles, Exact, Rounds int
	Tree, Priced, Assignment, Lower            int64
	Original, Greedy, Cut, Forward             int64
	BeforeRefine, AfterRefine                  int64
}

func (g *Graph) components() []Graph {
	s := make(sets, len(g.Groups))
	s.reset()
	for _, e := range g.Edges {
		s.join(e.U, e.V)
	}
	var parts []Graph
	index := make([]int, len(g.Groups))
	loc := make([]int, len(g.Groups))
	for i, a := range g.Groups {
		root := s.find(i)
		if index[root] == 0 {
			parts = append(parts, Graph{})
			index[root] = len(parts)
		}
		c := &parts[index[root]-1]
		loc[i] = len(c.Groups)
		c.Groups = append(c.Groups, a)
	}
	for _, e := range g.Edges {
		c := &parts[index[s.find(e.U)]-1]
		c.Edges = append(c.Edges, Edge{loc[e.U], loc[e.V], e.Distance})
	}
	return parts
}

// Optimize returns a path cover on the original rows and certificates on
// the deduplicated, nonempty groups. It prices degree violations for up to
// rounds iterations and solves unresolved components of at most exactSize
// groups by subset DP. Aggregation is valid since an unprofitable arc can
// always be replaced with a restart.
func (g *Graph) Optimize(rows [][]uint16, rounds, exactSize int) Report {
	if rounds < 0 || rounds > 4096 || exactSize < 0 || exactSize > 18 {
		panic("roworder: invalid search budget")
	}
	var report Report
	perm := make([]int, 0, len(rows))
	perm = append(perm, g.Empty...)
	for _, part := range g.components() {
		n := len(part.Groups)
		report.Components++
		report.Largest = max(report.Largest, n)
		if n == 1 {
			a := part.Groups[0]
			d := int64(len(a.IDs))
			perm = append(perm, a.Rows...)
			report.Tree += d
			report.Priced += d
			report.Assignment += d
			report.Lower += d
			report.Original += d
			report.Greedy += d
			report.Cut += d
			report.Forward += d
			report.BeforeRefine += d
			report.AfterRefine += d
			report.Exact++
			continue
		}
		data := make([][]uint16, n)
		ord := make([]int, n)
		for i, a := range part.Groups {
			data[i] = a.IDs
			ord[i] = i
		}
		slices.SortFunc(ord, func(i, j int) int { return part.Groups[i].Rows[0] - part.Groups[j].Rows[0] })
		best := Fixed(data, ord, false)
		report.Original += best.Reads
		consider := func(v []int) int64 {
			p := Fixed(data, v, false)
			if p.Reads < best.Reads {
				best = p
			}
			return p.Reads
		}
		m := part.model()
		report.Greedy += consider(m.join(make([]link, n)))
		match, lb := m.assignment(false)
		report.Assignment += lb
		report.Cycles += breakCycles(match)
		report.Cut += consider(m.join(match))
		forward, _ := m.assignment(true)
		report.Forward += consider(m.join(forward))
		report.BeforeRefine += best.Reads
		if lb < best.Reads && n > exactSize && rounds > 0 {
			v, cost := m.refine(best, lb, 4*rounds)
			if consider(v) > cost {
				panic("roworder: inconsistent move delta")
			}
		}
		report.AfterRefine += best.Reads
		iters := rounds
		if lb == best.Reads {
			iters = 0
		}
		b := part.bound(best.Reads, iters)
		report.Rounds = max(report.Rounds, b.Iterations)
		report.Tree += b.Tree
		report.Priced += b.Priced
		lb = max(lb, b.Priced)
		if n <= exactSize && lb < best.Reads {
			v, cost := m.exact()
			if consider(v) != cost || lb > cost {
				panic("roworder: inconsistent subset optimum")
			}
			lb = cost
		}
		if lb > best.Reads {
			panic("roworder: invalid certificate")
		}
		if lb == best.Reads {
			report.Exact++
		}
		report.Lower += lb
		for _, v := range best.Visits {
			perm = append(perm, part.Groups[v.Row].Rows...)
		}
	}
	report.Plan = Fixed(rows, perm, false)
	if report.Plan.Reads < report.Lower {
		panic("roworder: lower bound exceeded optimum")
	}
	return report
}
