package factorgrid

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func TestEncounterPaths(t *testing.T) {
	rng := rand.New(rand.NewPCG(243, 713))
	maxpaths, alternatives := 0, 0
	for k := 2; k <= 11; k++ {
		for r := 1; r <= k/2; r++ {
			w := make([]uint64, r+1)
			for trial := range 4 {
				for i, x := range rng.Perm(r + 1) {
					w[i] = uint64(2*x + 1)
				}
				a, x, y := radialFixture(rng, k, w, trial, 2*trial)
				v, err := source(a, len(x), len(y))
				if err != nil {
					t.Fatal(err)
				}
				z, ok := v.level()
				if !ok {
					t.Fatal(k, r, w)
				}
				paths := z.routes()
				maxpaths = max(maxpaths, len(paths))
				if len(paths) > 2 {
					alternatives++
				}
				if !slices.ContainsFunc(paths, func(b []uint64) bool { return slices.Equal(w, b) }) {
					t.Fatal(k, r, w, paths)
				}
				p, ok := z.match(w[0])
				if !ok || len(p.rr) != len(layerMasks(k, r)) {
					t.Fatal(k, r, w, p)
				}
				for i, u := range x {
					for j, b := range y {
						if (p.row[i] == p.col[j]) != (u == b) {
							t.Fatal(k, r, i, j)
						}
					}
				}
			}
		}
	}
	if maxpaths != 4 || alternatives == 0 {
		t.Fatal(maxpaths, alternatives)
	}
	t.Log("orientations at most", maxpaths, "cases with extra orientations", alternatives)
}

// For distance h between the rows, attainable distances i,j to a
// column obey |i-j|<=h and h<=i+j<=k-h. Beyond k=3r the upper
// bound is automatic, so this checks all fixed-word shape classes.
func TestEncounterBound(t *testing.T) {
	for r := 1; r < profileLimit; r++ {
		w := make([]uint64, r+1)
		for k := 2 * r; k <= 3*r; k++ {
			for h := 1; h <= r; h++ {
				var g encounters
				for i := range w {
					for j := 0; j < i; j++ {
						if i-j <= h && i+j >= h && i+j <= k-h {
							g.link(i, j)
						}
					}
				}
				path := g.path(w) != nil
				want := h == 1 || h == r && k == 2*r+1 || h == 2 && (r == 2 && k >= 5 || r == 3 && k == 6)
				if path != want {
					t.Fatal(k, r, h, g, path)
				}
			}
		}
	}
	var g encounters
	g.link(0, 1)
	g.link(2, 3)
	g.link(3, 4)
	g.link(2, 4)
	if g.path(make([]uint64, 5)) != nil {
		t.Fatal("disconnected")
	}
}
