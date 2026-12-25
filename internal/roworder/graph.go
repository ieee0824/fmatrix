// Package roworder plans one-pass reconstruction of P times a table of
// partial products. Rows contain sorted, distinct, zero-based column IDs.
// Costs count table references, with free restarts from zero.
package roworder

import "slices"

// A Group holds equal nonempty rows, which can be processed consecutively.
type Group struct {
	IDs  []uint16
	Rows []int
}

// Edge joins two different groups. The smaller-degree endpoint comes first.
// Starting from U and continuing to V saves len(V.IDs)-Distance references.
// The reverse direction is useful only if len(U.IDs)>Distance.
type Edge struct{ U, V, Distance int }

type Graph struct {
	Groups []Group
	Empty  []int
	Edges  []Edge
	// Candidates counts distinct pairs surviving the rare-prefix filter.
	// Probes counts posting entries and ID membership tests, excluding
	// construction, sorting, and the formation of equal-row groups.
	Candidates, Probes int64
}

// Build borrows the sorted ID lists. It visits only pairs intersecting a
// prefix of the smaller row, but keeps every strictly profitable pair.
func Build(rows [][]uint16) Graph {
	if len(rows) > 1<<16 {
		panic("roworder: too many rows")
	}
	var g Graph
	m := make([]int, 0, len(rows))
	columns := 0
	for i, r := range rows {
		if len(r) == 0 {
			g.Empty = append(g.Empty, i)
			continue
		}
		if len(r) > 65535 {
			panic("roworder: too many IDs")
		}
		for j := 1; j < len(r); j++ {
			if r[j] <= r[j-1] {
				panic("roworder: IDs must be sorted and unique")
			}
		}
		columns = max(columns, int(r[len(r)-1])+1)
		m = append(m, i)
	}
	slices.SortFunc(m, func(i, j int) int {
		if d := len(rows[i]) - len(rows[j]); d != 0 {
			return d
		}
		if d := slices.Compare(rows[i], rows[j]); d != 0 {
			return d
		}
		return i - j
	})
	for _, i := range m {
		if n := len(g.Groups); n != 0 && slices.Equal(rows[i], g.Groups[n-1].IDs) {
			g.Groups[n-1].Rows = append(g.Groups[n-1].Rows, i)
		} else {
			g.Groups = append(g.Groups, Group{rows[i], []int{i}})
		}
	}
	// Stable row numbers break ties in all later searches.
	slices.SortFunc(g.Groups, func(a, b Group) int {
		if d := len(a.IDs) - len(b.IDs); d != 0 {
			return d
		}
		return a.Rows[0] - b.Rows[0]
	})
	g.join(columns)
	return g
}

func (g *Graph) join(n int) {
	off := make([]int, n+1)
	for _, v := range g.Groups {
		for _, j := range v.IDs {
			off[int(j)+1]++
		}
	}
	for i := 1; i <= n; i++ {
		off[i] += off[i-1]
	}
	post := make([]int, off[n])
	cursor := slices.Clone(off[:n])
	for i, v := range g.Groups {
		for _, j := range v.IDs {
			post[cursor[j]] = i
			cursor[j]++
		}
	}
	copy(cursor, off)
	remaining := func(j uint16) int { return off[int(j)+1] - cursor[j] }
	freq := func(j uint16) int { return off[int(j)+1] - off[j] }
	hit := make([]int, len(g.Groups))
	stamp := make([]int, n)
	var ids []uint16
	var cand []int
	for u, a := range g.Groups {
		ids = append(ids[:0], a.IDs...)
		for _, j := range ids {
			cursor[j]++
			stamp[j] = u + 1
		}
		slices.SortFunc(ids, func(i, j uint16) int {
			if d := freq(i) - freq(j); d != 0 {
				return d
			}
			return int(i) - int(j)
		})
		p := (len(ids) + 1) / 2
		cand = cand[:0]
		var direct, tail int64
		for _, j := range ids[:p] {
			g.Probes += int64(remaining(j))
			for _, v := range post[cursor[j]:off[int(j)+1]] {
				if hit[v] == 0 {
					cand = append(cand, v)
					direct += int64(len(g.Groups[v].IDs))
				}
				hit[v]++
			}
		}
		g.Candidates += int64(len(cand))
		for _, j := range ids[p:] {
			tail += int64(remaining(j))
		}
		if direct < tail {
			g.Probes += direct
			for _, v := range cand {
				hit[v] = 0
				for _, j := range g.Groups[v].IDs {
					if stamp[j] == u+1 {
						hit[v]++
					}
				}
			}
		} else {
			g.Probes += tail
			for _, j := range ids[p:] {
				for _, v := range post[cursor[j]:off[int(j)+1]] {
					if hit[v] > 0 {
						hit[v]++
					}
				}
			}
		}
		for _, v := range cand {
			if 2*hit[v] > len(ids) {
				g.Edges = append(g.Edges, Edge{u, v, len(ids) + len(g.Groups[v].IDs) - 2*hit[v]})
			}
			hit[v] = 0
		}
	}
}

// Changes returns the numbers to remove and add, respectively.
func Changes(a, b []uint16) (int, int) {
	drop, add := len(a), len(b)
	for len(a) > 0 && len(b) > 0 {
		switch {
		case a[0] < b[0]:
			a = a[1:]
		case a[0] > b[0]:
			b = b[1:]
		default:
			drop--
			add--
			a = a[1:]
			b = b[1:]
		}
	}
	return drop, add
}
