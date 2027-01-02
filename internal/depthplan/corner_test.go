package depthplan

import "testing"

func TestCornerAllCuts(t *testing.T) {
	for m := 1; m <= 10; m++ {
		for w := 1; w <= 4; w++ {
			for k := 1; k <= 8; k++ {
				for f := m * w; f <= m*w+(m+w)*k; f++ {
					s := Shape{m, w, k, int64(f)}
					best := m*k + 1
					// All possible prefix lengths and row compositions.
					for e := 0; e <= k; e++ {
						n := 0
						if e < k {
							p := (f - m*w) / (m + w)
							if p == 0 {
								continue
							}
							n = 1 + (k-e-1)/p
						}
						if e == 0 {
							best = min(best, n)
							continue
						}
						for mask := 0; mask < 1<<(m-1); mask++ {
							x, calls := 0, n
							for y := 1; y <= m; y++ {
								if y < m && mask&(1<<(y-1)) == 0 {
									continue
								}
								if calls >= best || (y-x)*e+w*(y+e) > f {
									break
								}
								calls++
								x = y
							}
							if x == m {
								best = min(best, calls)
							}
						}
					}
					if best > m*k {
						best = 0
					}
					v := s.Corner(m*k + 1)
					if len(v) != best || s.Corner(best-1) != nil {
						t.Fatal(s, best, v)
					}
					if best > 0 {
						checkVisits(t, s, v)
						if len(s.Frontier(best)) == 0 {
							t.Fatal("corner should be feasible", s)
						}
					}
				}
			}
		}
	}
}
