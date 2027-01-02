package depthplan

import (
	"math/big"
	"testing"
)

func TestDepthBoundThreshold(t *testing.T) {
	// Directly test every integer q at the candidate level, with
	// the maximum possible number of A entries still unfinished.
	for m := 2; m <= 19; m++ {
		for w := 1; w <= 5; w++ {
			for f := 2 * m * w; f <= 4*m*w; f++ {
				s := Shape{m, w, 3, int64(f)}
				last := 1
				for level := 2; level <= m/2; level++ {
					ok := true
					for y := 1; y < level; y++ {
						d := f - w*(m+level)
						for q := 1; q <= min(m*y, f-w*(m+y)); q++ {
							a := f - w*(m+y) - q
							if q*f+a*d > f*d {
								ok = false
							}
						}
					}
					if ok {
						last = level
					}
				}
				if s.threshold() != int64(last) {
					t.Fatal(s, s.threshold(), last)
				}
			}
		}
	}
}

func TestDepthBoundExamples(t *testing.T) {
	for _, tc := range []struct{ k, steps, bound int }{
		{1024, 19, 19}, {1536, 30, 30}, {2048, 41, 41}, {3072, 63, 62},
	} {
		s := Shape{4096, 32, tc.k, 327680}
		base, raised := s.ExpansionBound(), s.DepthBound()
		if raised.Threshold != 48 || raised.Any.Cmp(raised.Wide) != 0 || raised.Any.Cmp(base.Any) < 0 ||
			raised.Any.Cmp(big.NewRat(int64(tc.bound-1), 1)) <= 0 || raised.Any.Cmp(big.NewRat(int64(tc.bound), 1)) > 0 {
			t.Fatal(tc, base, raised)
		}
		v := s.Frontier(tc.steps)
		if len(v) != tc.steps || s.Frontier(tc.steps-1) != nil {
			t.Fatal(tc, len(v))
		}
		checkVisits(t, s, v)
		t.Log(s, base.Any.FloatString(9), raised.Any.FloatString(9), raised.AnyAt, len(v))
	}
}
