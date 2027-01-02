package depthplan

import (
	"math"
	"testing"
)

// Unit jobs ordered as in the exposure relaxation, indexed from 1.
// Row i counts down from physical row M-1. Terms increase from 0.
func unitExposure(m, e, i, r int) int {
	switch {
	case r > e:
		return m + 1
	case i <= e:
		return max(2*i-1, 2*r)
	case i <= m-e:
		return i + e
	default:
		return m + min(i-(m-e), r)
	}
}

func TestStaircaseHistogram(t *testing.T) {
	cases, pairs := 0, 0
	for m := 2; m <= 32; m++ {
		for w := 1; w <= 9; w++ {
			for _, k := range []int{m / 2, 2*m + 3} {
				for e := 1; e <= m/2; e++ {
					s := Shape{m, w, k, int64(2 * m * w)}
					v := s.Staircase(e)
					checkVisits(t, s, v)
					z := make([]int, 2*m+1)
					step := min(m/2, int(math.Sqrt(float64(m*w))))
					active := 0
					for _, b := range v {
						if !b.Add {
							active += b.Rows
						}
						level := active + b.Hi - b.Lo
						for i := b.Begin; i < b.Begin+b.Rows; i++ {
							for r := b.At; r < b.At+b.Depth; r++ {
								q := unitExposure(m, e, m-i, r+1)
								if level < q-2*step || level > q+2*step || level > m+m/2 {
									t.Fatal("charge", s, e, i, r, level, q, step, b)
								}
								z[q]++
								pairs++
							}
						}
					}
					for a, got := range z {
						want := 0
						switch {
						case a <= 2*e:
							want = a / 2
						case a <= m:
							want = e
						case a <= m+e:
							want = 2*(m+e-a) + 1
						}
						if a == m+1 {
							want += m * (k - e)
						}
						if got != want {
							t.Fatal("histogram", s, e, a, got, want)
						}
					}
					cases++
				}
			}
		}
	}
	t.Log(cases, "schedules", pairs, "unit jobs")
}

func TestStaircaseDomain(t *testing.T) {
	s := Shape{12, 3, 5, 72}
	if s.Staircase(0) != nil || s.Staircase(6) != nil {
		t.Fatal("outside crossing interval")
	}
	s.Words--
	if s.Staircase(2) != nil {
		t.Fatal("insufficient workspace")
	}
	// Even one output column is allowed. Blocking K-e into single
	// full-height calls would be impossible here.
	s = Shape{4096, 1, 2048, 8192}
	a := s.Staircase(s.ExpansionBound().WideAt)
	checkVisits(t, s, a)
	if len(a) >= 2048 {
		t.Fatal("unexpected count", len(a))
	}
}
