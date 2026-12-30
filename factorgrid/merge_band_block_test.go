package factorgrid

import (
	"math/bits"
	"math/rand/v2"
	"testing"
)

func TestMergeBandBlockBound(t *testing.T) {
	rng := rand.New(rand.NewPCG(6414, 2206))
	tests, improved := 0, 0
	for d := 3; d <= 33; d++ {
		for trial := range 12 {
			var terms []MergeTerm
			r := d + trial
			for y := range r {
				for x := range d {
					if y == 0 || rng.IntN(14) > trial {
						v := int64(1)
						if rng.IntN(19) == 0 {
							v = int64(1 + rng.IntN(5))
						}
						terms = append(terms, MergeTerm{y, x, v})
					}
				}
			}
			opt, err := CompileMergeSparse(terms, r, d, MergeOptions{Mode: MergeIntervals})
			if err != nil {
				t.Fatal(err)
			}
			for _, b := range []int{2, 3, 4, 5, 8, 13, 16, d - 1, d} {
				if b > d {
					continue
				}
				q := (d + b) / (b + 1)
				p, s, err := CompileMergeBand(terms, r, d, b, MergeSearchOptions{})
				if err != nil {
					t.Fatal(err)
				}
				block, exact := s.Costs[4], opt.Stats().Additions
				if block < exact || block > (1+bits.Len(uint(q-1)))*exact || p.Stats().Additions > block {
					t.Fatal(d, b, trial, q, exact, s)
				}
				if block < min(s.Costs[0], s.Costs[1], s.Costs[2], s.Costs[3]) {
					improved++
				}
				tests++
			}
		}
	}
	t.Log("block trees, strictly best", tests, improved)
}
