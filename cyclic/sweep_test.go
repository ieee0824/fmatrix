package cyclic

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"
)

// Every prefix of every ternary pattern at all steps and offsets up
// to seven, including non-units and unreachable levels.
func TestAllRunPrefixes(t *testing.T) {
	count, size := 0, 1
	for k := 1; k <= 7; k++ {
		size *= 3
		x := make([]Pattern, k+1)
		for i := range x {
			x[i].Step = 1
			if i != 0 {
				x[i].Runs = append(x[i].Runs, Run{int32(i), 1})
			}
			if i != k {
				x[i].Runs = append(x[i].Runs, Run{int32(k), 0})
			}
		}
		y := make([]Pattern, size)
		for j := range y {
			q := j
			for h := range k {
				y[j].Runs = append(y[j].Runs, Run{int32(h + 1), int32(q%3) - 1})
				q /= 3
			}
		}
		for a := range k {
			for b := range k {
				for j := range y {
					y[j].Step, y[j].Offset = int32(a), int32(b)
				}
				checkRuns(t, k, x, y)
				count += len(x) * len(y)
			}
		}
	}
	t.Log(count)
}

func compareLong(t *testing.T, k int, x, y []Pattern) {
	t.Helper()
	p := patternPlan(t, k, x, y)
	m, _, n := p.Dims()
	want, got := make([]int64, m*n), make([]int64, m*n)
	for i := range m {
		p.simpleRow(want[i*n:(i+1)*n], i, byFloors)
	}
	if err := p.Mul(got); err != nil || !slices.Equal(got, want) {
		t.Fatal(k, x, y, got, want, err)
	}
	clear(got)
	if err := p.MulSweep(got, make([]RunEvent, p.WorkLen())); err != nil || !slices.Equal(got, want) {
		t.Fatal(k, x, y, got, want, err)
	}
}

func TestLongSweep(t *testing.T) {
	rng := rand.New(rand.NewPCG(91821, 32812484))
	for i := range 3000 {
		k := []int{math.MaxInt32, 1 << 30, 3 * 5 * 7 * 11 * 65536, 65537, 1 + rng.IntN(math.MaxInt32)}[i%5]
		x, y := make([]Pattern, 2), make([]Pattern, 2)
		for j := range x {
			p, q := k, k
			if j == 1 {
				if k%3 == 0 {
					p = k / 3
				}
				if k%2 == 0 {
					q = k / 2
				}
			}
			x[j] = randomPattern(rng, p, 2+rng.IntN(14))
			y[j] = randomPattern(rng, q, 2+rng.IntN(14))
			if i%11 == 0 {
				y[j].Step = x[j].Step
			}
			if i%13 == 0 {
				y[j].Step = -x[j].Step
			}
		}
		compareLong(t, k, x, y)
	}
	x := []Pattern{{math.MinInt32, math.MaxInt32 - 2, []Run{{1, math.MinInt32}, {math.MaxInt32 - 1, math.MaxInt32}, {math.MaxInt32, math.MinInt32}}}}
	y := []Pattern{{-2, -1, []Run{{math.MaxInt32 - 2, 2}, {math.MaxInt32 - 1, -2}, {math.MaxInt32, 2}}}}
	compareLong(t, math.MaxInt32, x, y)
	compareLong(t, math.MaxInt32, y, x)
}

func TestSweepManyCuts(t *testing.T) {
	rng := rand.New(rand.NewPCG(949, 718))
	for _, k := range []int{5040, 65536, 65537} {
		x, y := randomPattern(rng, k, 260), randomPattern(rng, k, 310)
		x.Step, y.Step = 1, 257
		checkRuns(t, k, []Pattern{x}, []Pattern{y})
		if k%16 == 0 {
			// Fold many thousands of changes down to at most sixteen bins.
			x.Step, y.Step = int32(k/16), -1
			checkRuns(t, k, []Pattern{x}, []Pattern{y})
		}
	}
}
