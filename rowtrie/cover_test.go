package rowtrie

import (
	"math/bits"
	"testing"
)

// Check the old ensemble-computation reduction under our more restrictive
// order and cut rules. There is one common column and two endpoints per row.
func TestVertexCoverIdentity(t *testing.T) {
	const vertices = 4
	var pairs []int
	for u := range vertices {
		for v := 0; v < u; v++ {
			pairs = append(pairs, 1<<u|1<<v)
		}
	}
	for graph := 1; graph < 1<<len(pairs); graph++ {
		m, k := bits.OnesCount(uint(graph)), vertices+1
		var a []int8
		for i, e := range pairs {
			if graph>>i&1 == 0 {
				continue
			}
			a = append(a, 1)
			for v := range vertices {
				a = append(a, int8(e>>v&1))
			}
		}
		cover := vertices
		for s := range 1 << vertices {
			ok := true
			for i, e := range pairs {
				if graph>>i&1 != 0 && s&e == 0 {
					ok = false
					break
				}
			}
			if ok {
				cover = min(cover, bits.OnesCount(uint(s)))
			}
		}
		want := uint64(m + cover)
		best, ok := exhaustiveOrder(a, m, k, Options{})
		got, err := OptimizeFree(a, m, k, Options{}, 1<<k)
		if !ok || err != nil || got.Additions != want || best.Additions != want {
			t.Fatalf("graph=%06b cover=%d, want %d, all=%v planner=%v err=%v", graph, cover, want, best, got, err)
		}
	}
}
