package depthplan

import (
	"math"
	"testing"
)

func TestCutOnProductLine(t *testing.T) {
	for l := int64(1); l <= 8; l++ {
		for r := 2 * l * l; r <= 1400; r += 13 {
			x := r + l*l
			for c0 := l + 1; c0 <= 5*l+25; c0 += 3 {
				s := c0 + (2*x+c0-1)/c0
				for _, high := range []bool{false, true} {
					c := rootCut(r, l, c0, high)
					if high && c < c0 || !high && c > c0 || (s-c)%2 != 0 || c*(s-c) > 2*x {
						t.Fatal(r, l, c0, s, high, c)
					}
					step := int64(2)
					if high {
						step = -2
					}
					for j := c + step; high && j >= c0 || !high && j <= c0; j += step {
						if j*(s-j) <= 2*x {
							t.Fatal("closer point", s, c0, c, j)
						}
					}
				}
			}
		}
	}
}

func TestRootPanels(t *testing.T) {
	for m := 1; m <= 160; m++ {
		for l := 1; l <= min(m, 12); l++ {
			for _, f := range []int{2 * m * l, 2*m*l + 1, 5 * m * l / 2, 3 * m * l, 11 * m * l} {
				s := Shape{m, l, 59, int64(f)}
				p := s.RootBands()
				if s.possible() {
					checkPlan(t, s, p)
				} else if p != nil {
					t.Fatal(s)
				}
			}
		}
	}
	for _, s := range []Shape{
		{1 << 30, 1 << 29, 17, 1 << 61},
		{1 << 30, 1 << 24, 1 << 20, 1 << 55},
		{math.MaxInt32, math.MaxInt32, 1, math.MaxInt64},
	} {
		checkPlan(t, s, s.RootBands())
	}
}

// Fractional call count for a fixed integer band partition in the
// long-depth limit. This retains all capacity floors.
func limitRate(s Shape, p []Band) float64 {
	var done int64
	var cost float64
	for _, b := range p {
		done += int64(b.Rows) * int64(s.Cols)
		d := (s.Words - done) / (int64(b.Rows) + int64(s.Cols))
		cost += float64(s.Cols) / float64(d)
	}
	return cost
}
func TestRootSecondTerm(t *testing.T) {
	const sigma = 1.5
	leading := math.Log((sigma + 1) / sigma)
	second := 2 * math.Sqrt2 * (1/math.Sqrt(sigma) - 1/math.Sqrt(sigma+1))
	for _, l := range []int{1, 2, 7, 64} {
		var last float64
		for e := 8; e <= 22; e += 2 {
			r := 1 << e
			m := r * l
			s := Shape{m, l, 100000, int64(m) * int64(l) * 5 / 2}
			p := s.RootBands()
			checkPlan(t, s, p)
			cost := limitRate(s, p)
			scaled := (cost - leading) * math.Sqrt(float64(r))
			if scaled < second-1e-9 {
				t.Fatal("lower bound", l, r, cost, scaled)
			}
			last = scaled
		}
		t.Logf("L=%d last scaled gap=%.9f limit=%.9f", l, last, second)
		if math.Abs(last-second) > 0.2 {
			t.Fatal(l, last, second)
		}
	}
}
