package roworder

import (
	"math/bits"
	"slices"

	"fmatrix/internal/scanbound"
)

// Visit computes one original row. A start discards the running sum.
type Visit struct {
	Row   int
	Start bool
}

type Plan struct {
	Visits []Visit
	Reads  int64
}

// Fixed finds a best partition of the supplied permutation into intervals
// walked from either end. With packed=true minimize the old span format's
// words, otherwise minimize references. Reads always counts references.
func Fixed(rows [][]uint16, perm []int, packed bool) Plan {
	n := len(rows)
	if perm == nil {
		perm = make([]int, n)
		for i := range perm {
			perm[i] = i
		}
	}
	if len(perm) != n || n > 65536 {
		panic("roworder: invalid permutation length")
	}
	seen := make([]bool, n)
	steps := make([]scanbound.Step, n)
	for i, v := range perm {
		if seen[v] || len(rows[v]) > 65535 {
			panic("roworder: repeated or oversized row")
		}
		seen[v] = true
		steps[i].Degree = uint16(len(rows[v]))
		if i > 0 {
			x, y := Changes(rows[perm[i-1]], rows[v])
			steps[i].Drop, steps[i].Add = uint16(x), uint16(y)
		}
	}
	return visitsFor(steps, perm, scanbound.Solve(steps, packed, scanbound.Endpoints).Spans)
}

func visitsFor(steps []scanbound.Step, perm []int, spans []scanbound.Span) Plan {
	p := Plan{Visits: make([]Visit, 0, len(perm))}
	for _, s := range spans {
		dir := 1
		if s.Root > s.Lo {
			dir = -1
		}
		for i := s.Root; i >= s.Lo && i <= s.Hi; i += dir {
			p.Visits = append(p.Visits, Visit{perm[i], i == s.Root})
			if i == s.Root {
				p.Reads += int64(steps[i].Degree)
			} else {
				v := steps[max(i, i-dir)]
				p.Reads += int64(v.Drop) + int64(v.Add)
			}
		}
	}
	return p
}

type link struct{ from, to, gain int }
type model struct {
	degree []int
	arcs   []link
	adj    [][]link
	total  int64
}

func (g *Graph) model() model {
	m := model{degree: make([]int, len(g.Groups)), adj: make([][]link, len(g.Groups))}
	for i, a := range g.Groups {
		m.degree[i] = len(a.IDs)
		m.total += int64(m.degree[i])
	}
	for _, e := range g.Edges {
		m.arcs = append(m.arcs, link{e.U, e.V, m.degree[e.V] - e.Distance})
		if m.degree[e.U] > e.Distance {
			m.arcs = append(m.arcs, link{e.V, e.U, m.degree[e.U] - e.Distance})
		}
	}
	slices.SortFunc(m.arcs, func(a, b link) int {
		if a.gain != b.gain {
			return b.gain - a.gain
		}
		if a.to != b.to {
			return a.to - b.to
		}
		return a.from - b.from
	})
	for _, e := range m.arcs {
		m.adj[e.from] = append(m.adj[e.from], e)
	}
	return m
}

// Maximum-weight assignment with an unlimited outside option of value zero.
// A one-unit auction bid on weights scaled by n+1 leaves a duality gap at
// most n in scaled units. Both primal optima are integral multiples of n+1.
// If forward, allow only increasing group indices (an acyclic restriction).
func (m *model) assignment(forward bool) ([]link, int64) {
	n := len(m.degree)
	scale := int64(n + 1)
	price := make([]int64, n)
	owner := make([]int, n)
	next := make([]link, n)
	queue := make([]int, n)
	for i := range queue {
		queue[i] = n - 1 - i
		owner[i] = -1
	}
	for len(queue) > 0 {
		u := queue[len(queue)-1]
		queue = queue[:len(queue)-1]
		var best link
		var top, second int64
		for _, a := range m.adj[u] {
			if forward && u >= a.to {
				continue
			}
			raw := scale * int64(a.gain)
			if raw <= second {
				break
			} // lists are in decreasing gain order
			v := raw - price[a.to]
			if v > top {
				top, second, best = v, top, a
			} else if v > second {
				second = v
			}
		}
		if top == 0 {
			continue
		}
		j := best.to
		if old := owner[j]; old >= 0 {
			next[old] = link{}
			queue = append(queue, old)
		}
		owner[j], next[u] = u, best
		price[j] += top - second + 1
	}
	cost := m.total
	for _, a := range next {
		cost -= int64(a.gain)
	}
	return next, cost
}

// Cut a least valuable arc in every directed cycle. With positive gains
// there are no self-loops, so at least half the assigned savings survive.
func breakCycles(next []link) int {
	seen := make([]int, len(next))
	cycles := 0
	for i := range next {
		j := i
		for seen[j] == 0 && next[j].gain != 0 {
			seen[j] = i + 1
			j = next[j].to
		}
		if seen[j] != i+1 {
			continue
		}
		cycles++
		worst := j
		for v := next[j].to; v != j; v = next[v].to {
			if next[v].gain < next[worst].gain {
				worst = v
			}
		}
		next[worst] = link{}
	}
	return cycles
}

type sets []int

func (s sets) reset() {
	for i := range s {
		s[i] = -1
	}
}
func (s sets) find(i int) int {
	for s[i] >= 0 {
		p := s[i]
		if s[p] >= 0 {
			s[i] = s[p]
		}
		i = p
	}
	return i
}
func (s sets) join(i, j int) bool {
	i, j = s.find(i), s.find(j)
	if i == j {
		return false
	}
	if s[i] > s[j] {
		i, j = j, i
	}
	s[i] += s[j]
	s[j] = i
	return true
}

// Join available ends by decreasing directed savings. next must be a
// collection of disjoint paths (including isolated rows).
func (m *model) join(next []link) []int {
	sets := make(sets, len(next))
	sets.reset()
	in := make([]bool, len(next))
	for _, a := range next {
		if a.gain > 0 {
			sets.join(a.from, a.to)
			in[a.to] = true
		}
	}
	for _, a := range m.arcs {
		if next[a.from].gain == 0 && !in[a.to] && sets.join(a.from, a.to) {
			next[a.from] = a
			in[a.to] = true
		}
	}
	order := make([]int, 0, len(next))
	for i, v := range in {
		if v {
			continue
		}
		for j := i; ; j = next[j].to {
			order = append(order, j)
			if next[j].gain == 0 {
				break
			}
		}
	}
	return order
}

// Subset DP in savings form. A missing arc has gain zero, representing a
// free choice to stop and pay the independent cost at the following row.
func (m *model) exact() ([]int, int64) {
	n := len(m.degree)
	if n == 0 {
		return nil, 0
	}
	gain := make([]int, n*n)
	for _, a := range m.arcs {
		gain[a.from*n+a.to] = a.gain
	}
	all := (1 << n) - 1
	dp := make([]int32, n*(all+1))
	prev := make([]uint8, len(dp))
	for mask := 1; mask <= all; mask++ {
		for b := mask; b != 0; b &= b - 1 {
			i := bits.TrailingZeros(uint(b))
			u := mask ^ (1 << i)
			var best int32
			var from uint8
			for c := u; c != 0; c &= c - 1 {
				j := bits.TrailingZeros(uint(c))
				score := dp[u*n+j] + int32(gain[j*n+i])
				if score >= best {
					best, from = score, uint8(j)
				}
			}
			dp[mask*n+i], prev[mask*n+i] = best, from
		}
	}
	last := 0
	for j := 1; j < n; j++ {
		if dp[all*n+j] > dp[all*n+last] {
			last = j
		}
	}
	cost := m.total - int64(dp[all*n+last])
	order := make([]int, n)
	for j := n - 1; j >= 0; j-- {
		order[j] = last
		last, all = int(prev[all*n+last]), all^(1<<last)
	}
	return order, cost
}
