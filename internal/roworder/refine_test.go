package roworder

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func directCost(rows [][]uint16, order []int) int64 {
	var prior []uint16
	var cost int64
	for _, i := range order {
		d, p := Changes(prior, rows[i])
		cost += int64(min(len(rows[i]), d+p))
		prior = rows[i]
	}
	return cost
}

func TestRefineMoves(t *testing.T) {
	r := rand.New(rand.NewPCG(278, 103))
	for s := 0; s < 1500; s++ {
		v := make([]int, 4+r.IntN(22))
		for i := range v {
			v[i] = 1 + r.IntN(511)
			if s%2 == 0 {
				v[i] |= 7
			}
		}
		g := Build(maskRows(v))
		rows := make([][]uint16, len(g.Groups))
		for i, a := range g.Groups {
			rows[i] = a.IDs
		}
		m := g.model()
		order := r.Perm(len(g.Groups))
		old := Plan{Reads: directCost(rows, order)}
		for _, i := range order {
			old.Visits = append(old.Visits, Visit{Row: i})
		}
		v, cost := m.refine(old, 0, 50)
		if cost != directCost(rows, v) || cost > old.Reads {
			t.Fatalf("bad score %v %v", v, cost)
		}
		slices.Sort(v)
		for i, x := range v {
			if x != i {
				t.Fatal("lost row", v)
			}
		}
	}
}
