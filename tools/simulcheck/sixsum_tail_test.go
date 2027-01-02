package main

import (
	"math"
	"os"
	"testing"
)

// Nonnegative operations only. Keep each intermediate value rounded
// outward, including the subnormal range. The next representable value
// after the correctly rounded operation is always an upper bound.
func sixUp(x float64) float64 { return math.Nextafter(x, math.Inf(1)) }
func sixAdd(x, y float64) float64 {
	if x == 0 {
		return y
	}
	if y == 0 {
		return x
	}
	return sixUp(x + y)
}
func sixMul(x, y float64) float64 {
	if x == 0 || y == 0 {
		return 0
	}
	return sixUp(x * y)
}
func sixThird(x float64) float64 {
	if x == 0 {
		return 0
	}
	return sixUp(x / 3)
}

func sixBinomial(k int) []float64 {
	a := make([]float64, k+1)
	a[0] = 1
	for i := 1; i <= k; i++ {
		for j := i; j > 0; j-- {
			a[j] = sixThird(sixAdd(a[j], 2*a[j-1]))
		}
		a[0] = sixThird(a[0])
	}
	return a
}

type sixTails [][]float64

const sixLMax = 1500

// S_t is a sum of independent uniform trits. Keep one-sided tails
// P(S_t >= j). Only rows t=n,5n,6n are needed at the studied depths.
func sixDistributions(k int) sixTails {
	maxT := 6 * k
	p := make(sixTails, maxT+1)
	a, b := make([]float64, maxT+2), make([]float64, maxT+2)
	a[0] = 1
	for t := 0; t <= maxT; t++ {
		width := 0
		if t <= k {
			width = t
		}
		if t%5 == 0 && t <= 5*k {
			width = max(width, min(t, sixLMax+1))
		}
		if t%6 == 0 {
			width = max(width, min(t, 6*sixLastBase))
		}
		if width > 0 {
			v := make([]float64, width+1)
			sum := 0.0
			for j := t; j >= 1; j-- {
				sum = sixAdd(sum, a[j])
				if j <= width {
					v[j] = sum
				}
			}
			p[t] = v
		}
		if t == maxT {
			break
		}
		b[0] = sixThird(sixAdd(a[0], 2*a[1]))
		for j := 1; j <= t+1; j++ {
			b[j] = sixThird(sixAdd(sixAdd(a[j-1], a[j]), a[j+1]))
		}
		a, b = b, a
	}
	return p
}

func (p sixTails) ge(t, j int) float64 {
	if j <= 0 {
		return 1
	}
	if j > t {
		return 0
	}
	return p[t][j]
}

func sixChoose(n, k int) int64 {
	v := int64(1)
	for i := 1; i <= k; i++ {
		v = v * int64(n+1-i) / int64(i)
	}
	return v
}

// Condition on the support size m of one right-hand column. Its
// signed correlations with any five other columns sum to S_(5m).
func (p sixTails) rowExceeds(f []float64, limit int) float64 {
	sets := float64(32 * sixChoose(87, 5))
	sum := 0.0
	for m, prob := range f {
		v := min(1, sixMul(sets, p.ge(5*m, limit+1-m)))
		sum = sixAdd(sum, sixMul(prob, v))
	}
	return min(1, sixMul(88, sum))
}

type sixRisk struct{ raw, extra, top, total float64 }

// An upper bound on the expected fraction of output entries that
// need an exact dot. The union is taken before averaging over n.
// No independence of the Gram bound and the output is assumed.
func (p sixTails) risk(k, b int) (z sixRisk) {
	r := sixChoice(k, b)
	f := sixBinomial(k)
	gram := map[int]float64{}
	for h := 512; h <= sixLMax; h += 4 {
		gram[h] = p.rowExceeds(f, h)
	}
	gram[6*k] = 0
	const cap = 138
	l1 := 0
	for _, u := range r.weight {
		l1 += sidonAbs(u)
	}
	if cap*l1 >= 1<<24 || r.c != r.b+1 || r.b <= 2*(cap+2) {
		panic("digit envelope")
	}
	upper := (1<<24 - (r.b+1)*cap + r.b*r.c - 1) / (r.b * r.c)
	sets := float64(64 * sixChoose(88, 6))
	for n, prob := range f {
		// A nonfinite primary costs three dots in its own slot.
		tail := p.ge(n, cap+1)
		raw := min(1, sixAdd(sixMul(4, p.ge(n, upper)), sixMul(8, tail)))
		// A large low digit or nonfinite check may lose the whole group.
		extra := min(1, sixMul(8*sixSpan, tail))
		top := 1.0
		for h, miss := range gram {
			cost := sixLargest{h, h, h, h, h, h}
			first := r.bound(n, cost).first
			top = min(top, sixAdd(miss, sixMul(sets, p.ge(6*n, first))))
		}
		z.raw = sixAdd(z.raw, sixMul(prob, raw))
		z.extra = sixAdd(z.extra, sixMul(prob, extra))
		z.top = sixAdd(z.top, sixMul(prob, top))
		z.total = sixAdd(z.total, sixMul(prob, min(1, sixAdd(sixAdd(raw, extra), top))))
	}
	return
}

func TestSixTailRecurrence(t *testing.T) {
	p := sixDistributions(8)
	for n := 0; n <= 8; n++ {
		freq := make([]int, n+1)
		support := make([]int, n+1)
		count := 0
		var walk func(int, int, int)
		walk = func(i, x, m int) {
			if i == n {
				for j := 1; j <= x; j++ {
					freq[j]++
				}
				support[m]++
				count++
				return
			}
			walk(i+1, x, m)
			walk(i+1, x-1, m+1)
			walk(i+1, x+1, m+1)
		}
		walk(0, 0, 0)
		for j, v := range sixBinomial(n) {
			exact := float64(support[j]) / float64(count)
			if v < exact || v > exact+1e-12 {
				t.Fatal(n, j, v, exact)
			}
		}
		for j := 1; j <= n+1; j++ {
			exact := 0.0
			if j <= n {
				exact = float64(freq[j]) / float64(count)
			}
			if got := p.ge(n, j); got < exact || got > exact+1e-12 {
				t.Fatal(n, j, got, exact)
			}
		}
	}
}

func TestSixTheory(t *testing.T) {
	if os.Getenv("FMATRIX_SIX_THEORY") != "1" {
		t.Skip("opt-in probability bounds")
	}
	p := sixDistributions(1152)
	for _, k := range []int{896, 1024, 1088, 1152} {
		best, score := 0, math.Inf(1)
		for _, b := range sixBases() {
			v := p.risk(k, b)
			if v.total < score {
				best, score = b, v.total
			}
			t.Logf("depth=%d base=%d raw=%.12g extra=%.12g top=%.12g total=%.12g", k, b, v.raw, v.extra, v.top, v.total)
		}
		t.Logf("choice depth=%d base=%d risk=%.12g", k, best, score)
		if got := sixChoice(k, 0).b; got != best {
			t.Fatal("choice", k, best, got)
		}
	}
}
