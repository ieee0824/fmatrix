package roworder

import "slices"

// Bound prices violations of degree two in a minimum spanning tree rooted
// at zero. Only the nonzero rows have a degree constraint. Fixed-point
// arithmetic keeps every reported integer bound valid after rounding up.
type Bound struct {
	Tree, Priced int64
	Iterations   int
}

type pricedEdge struct {
	u, v         int
	base, weight int64
}

const scale int64 = 1024

func (g *Graph) bound(upper int64, rounds int) Bound {
	n := len(g.Groups)
	edges := make([]pricedEdge, 0, len(g.Edges)+n)
	for i, a := range g.Groups {
		edges = append(edges, pricedEdge{u: i, v: n, base: int64(len(a.IDs)) * scale})
	}
	for _, e := range g.Edges {
		edges = append(edges, pricedEdge{u: e.U, v: e.V, base: int64(e.Distance) * scale})
	}
	s := make(sets, n+1)
	price := make([]int64, n+1)
	degree := make([]int64, n+1)
	var b Bound
	for trial := 0; trial <= rounds; trial++ {
		for j := range edges {
			e := &edges[j]
			e.weight = e.base + price[e.u] + price[e.v]
		}
		slices.SortFunc(edges, func(a, b pricedEdge) int {
			if a.weight < b.weight {
				return -1
			}
			if a.weight > b.weight {
				return 1
			}
			if a.u != b.u {
				return a.u - b.u
			}
			return a.v - b.v
		})
		s.reset()
		clear(degree)
		used := 0
		var dual int64
		for _, e := range edges {
			if s.join(e.u, e.v) {
				dual += e.weight
				degree[e.u]++
				degree[e.v]++
				used++
				if used == n {
					break
				}
			}
		}
		var norm int64
		for i := range n {
			dual -= 2 * price[i]
			diff := degree[i] - 2
			if diff > 0 || price[i] > 0 {
				norm += diff * diff
			}
		}
		lower := (dual + scale - 1) / scale
		if trial == 0 {
			b.Tree = lower
		}
		b.Priced = max(b.Priced, lower)
		b.Iterations = trial
		if b.Priced >= upper || norm == 0 || trial == rounds {
			break
		}
		// A projected supergradient step. This affects search quality
		// only. Validity follows from the tree bound at each trial.
		step := max(int64(1), (upper*scale-dual)/norm/(1+int64(trial/4)))
		for i := range n {
			price[i] = max(0, min(int64(len(g.Groups[i].IDs))*scale, price[i]+step*(degree[i]-2)))
		}
	}
	return b
}
