package roworder

// BalancedExact minimizes 8R+3L on a fixed factorization, where R counts
// references and L charges d-1 for a nonempty start and the symmetric
// difference for a change. See ROW_JOINT.md for the simultaneous bound.
// It returns false before running subset DP if any component is too big.
func (g *Graph) BalancedExact(limit int) (Plan, bool) {
	if limit < 1 || limit > 18 {
		panic("roworder: invalid exact component limit")
	}
	parts := g.components()
	for i := range parts {
		if len(parts[i].Groups) > limit {
			return Plan{}, false
		}
	}
	var p Plan
	for _, row := range g.Empty {
		p.Visits = append(p.Visits, Visit{Row: row, Start: true})
	}
	for _, part := range parts {
		if len(part.Groups) == 1 {
			a := part.Groups[0]
			for i, row := range a.Rows {
				p.Visits = append(p.Visits, Visit{Row: row, Start: i == 0})
			}
			p.Reads += int64(len(a.IDs))
			continue
		}
		m := part.model()
		m.total = 11*m.total - 3*int64(len(part.Groups))
		// exact reads only arcs and total. All strictly useful arcs
		// survive this shift, so no second candidate index is needed.
		for j := range m.arcs {
			m.arcs[j].gain = 11*m.arcs[j].gain - 3
		}
		order, _ := m.exact()
		var last []uint16
		for _, k := range order {
			a := part.Groups[k]
			x, y := Changes(last, a.IDs)
			start := x+y >= len(a.IDs)
			p.Reads += int64(min(x+y, len(a.IDs)))
			for i, row := range a.Rows {
				p.Visits = append(p.Visits, Visit{Row: row, Start: start && i == 0})
			}
			last = a.IDs
		}
	}
	return p, true
}
