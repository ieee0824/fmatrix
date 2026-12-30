package factorgrid

import "testing"

// Reprice actual schedules rather than summing formulas for
// each possible cut. The terminal can itself be a requested
// identity. The maximum of the two control arrays matters.
func TestDegreeEdges(t *testing.T) {
	count := 0
	for k := 2; k <= 16; k++ {
		for r := 1; r <= k/2; r++ {
			for s := 1; s <= k/2; s++ {
				d := min(r, s)
				full := uint64(2)<<d - 1
				p, err := CompileDegrees(k, r, s, degreeWeights(d, full))
				if err != nil {
					t.Fatal(err)
				}
				v, e := p.prices()
				if e != nil {
					t.Fatal(e)
				}
				n := len(v.levels)
				for mask := uint64(1); mask <= full; mask++ {
					other := full &^ mask
					if other > mask {
						continue
					}
					groups := []uint64{mask}
					if other != 0 {
						groups = append(groups, other)
					}
					q, err := p.partition(groups)
					if err != nil {
						t.Fatal(err)
					}
					peak := 0
					var loss uint64
					for gi, g := range groups {
						next, size := n, 0
						if gi > 0 {
							loss += v.copies
						}
						for j := n - 1; j >= 0; j-- {
							if g>>v.levels[j]&1 == 0 {
								continue
							}
							e := v.step[j][next]
							loss += e.lost
							size += e.words
							next = j
						}
						peak = max(peak, size)
					}
					if peak != q.WorkLen() || p.Stats().Additions+int(loss) != q.Stats().Additions ||
						p.TransposeStats().Additions+int(loss) != q.TransposeStats().Additions {
						t.Fatal(k, r, s, mask, peak, q.WorkLen(), loss, p.Stats(), q.Stats())
					}
					count++
				}
			}
		}
	}
	t.Log(count, "partitions")
}
