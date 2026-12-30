package factorgrid

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func TestRotationProjectionPrices(t *testing.T) {
	rng := rand.New(rand.NewPCG(381, 803))
	grids, cells, wide := 0, 0, 0
	verify := func(g *rotationGrid) {
		g.priceDirect()
		ref := slices.Clone(g.cells)
		g.priceProjected()
		if !slices.Equal(ref, g.cells) {
			t.Fatal(g.x.nodes, g.y.nodes, ref, g.cells)
		}
		if min(len(g.x.nodes), len(g.y.nodes)) >= 4 {
			wide++
		}
		grids++
		cells += len(ref)
	}
	for i := range 320 {
		m, d := 1+rng.IntN(32), 2+rng.IntN(29)
		_, terms := testTierInput(rng, d, m, i)
		if i%2 == 0 {
			for _, v := range terms {
				if v.Row%3 == 0 {
					terms = append(terms, MergeTerm{v.Row + m, v.Col, v.Value})
				}
			}
			m *= 2
		}
		s, e := prepareMergeSearch(terms, m, d, MergeSearchOptions{})
		if e != nil {
			t.Fatal(e)
		}
		order, e := mergeEntryOrder(s.core)
		if e != nil {
			t.Fatal(e)
		}
		seed := splitDepth(d, MergeBalanced, nil)
		tree := newRotationTree(seed.values)
		if i%3 == 0 {
			tree = newRotationTree(splitDepth(d, MergePrefix, nil).values)
		}
		prev := len(s.core)
		for pass := 0; pass < 3; pass++ {
			r := tree.improve(s.core, order, 1+i%11, verify)
			_, depth := tree.schedule()
			p, e := s.build(depth)
			if e != nil || r.before > prev || pass > 0 && r.before != prev || p.Stats().Additions != r.adds || r.adds > r.before {
				t.Fatal(i, pass, prev, r, p, e)
			}
			prev = r.adds
		}
	}
	if wide == 0 {
		t.Fatal("missing wide grids")
	}
	t.Log("grids, cells, wide", grids, cells, wide)
}
