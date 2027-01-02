package main

import (
	"fmt"
	"math"

	"fmatrix/internal/depthplan"
)

// DEPTH_STRIPS.md and ROOT_STRIPS.md. These floating evaluations are
// descriptive. Only the rational certificate in depthplan.Bound is
// used to decide whether a finite schedule is globally optimal.
type stripRelax struct {
	r, spare float64
}

func (v stripRelax) shot(n int, x float64) (left, cost float64) {
	left = v.r
	for i := range n {
		left -= x
		z := v.spare + left
		if z <= 0 {
			return -1, math.Inf(1)
		}
		cost += (1 + x) / z
		if i+1 < n {
			if left <= 0 {
				return -1, cost
			}
			x = z * (x + 1) / (z + x + 1)
		}
	}
	return
}

// If the first cut at height one already passes the endpoint, the
// constrained optimizer has an active first constraint. Strip it off.
func (v stripRelax) fixed(n int) float64 {
	if n < 1 || float64(n) > v.r {
		return math.Inf(1)
	}
	cost := 0.0
	for n > 1 {
		if left, _ := v.shot(n, 1); left >= 0 {
			break
		}
		v.r--
		n--
		cost += 2 / (v.spare + v.r)
	}
	if n == 1 {
		return cost + (1+v.r)/v.spare
	}
	lo, hi := 1.0, v.r
	for range 80 {
		x := (lo + hi) / 2
		if x == lo || x == hi {
			break
		}
		if left, _ := v.shot(n, x); left > 0 {
			lo = x
		} else {
			hi = x
		}
	}
	_, c := v.shot(n, lo)
	return cost + c
}

// A genuine optimum never has a height-one band when m>=2.
// For all larger counts after the first active constraint, no
// unconstrained shot starting at one can reach the required endpoint.
func (v stripRelax) minimum() (int, float64) {
	if v.r < 1 || v.spare < v.r {
		panic("continuous strip domain")
	}
	if v.r*v.r <= 4*v.spare {
		return 1, (1 + v.r) / v.spare
	}
	lo, hi := 1, min(int(v.r), 1+int(v.r/math.Sqrt(v.spare)))
	for lo < hi {
		n := (lo + hi) / 2
		left, _ := v.shot(n+1, 1)
		if left <= 0 || v.fixed(n) <= v.fixed(n+1) {
			hi = n
		} else {
			lo = n + 1
		}
	}
	return lo, v.fixed(lo)
}

func (v stripRelax) terms() (lower, count, fourth float64) {
	a, b := math.Sqrt(v.r+v.spare), math.Sqrt(v.spare)
	d := 1 / math.Sqrt2
	lower = 2*math.Log(a/b) + 2*math.Sqrt2*(1/b-1/a) + (5.0/6)*(1/(b*b)-1/(a*a))
	count = (a-b)/d + 2*math.Log(a/b)/3
	delta := count - math.Round(count)
	fourth = lower + 11/(216*d)*(1/(b*b*b)-1/(a*a*a)) + 3*d*delta*delta/(a*a*a-b*b*b)
	return
}

func stripRate(s depthplan.Shape, p []depthplan.Band) float64 {
	var rate float64
	done := 0
	for _, b := range p {
		done += b.Rows
		d := (s.Words - int64(done)*int64(s.Cols)) / (int64(b.Rows) + int64(s.Cols))
		rate += float64(s.Cols) / float64(d)
	}
	return rate
}

func showStrips() {
	fmt.Println("rows,cols,k,words,ratio,spare_ratio,possible_whole,whole_calls,strict_lower,strip_calls,certified,first_bands,min_bands,one_more_bands,root_calls,root_bands,root_rate,continuous_bands,continuous_rate,three_terms,band_estimate,four_terms")
	emit := func(m, l, k int, f int64) {
		s := depthplan.Shape{Rows: m, Cols: l, Inner: k, Words: f}
		upper := s.Shortest()
		n := depthplan.Calls(upper)
		few := s.FewestBands(n)
		more := s.FewestBands(n + 1)
		root := s.RootBands()
		sp := f - int64(m)*int64(l)
		d := sp / int64(m+l)
		whole := 0
		if d > 0 {
			whole = 1 + int(int64(k-1)/d)
		}
		v := stripRelax{float64(m) / float64(l), float64(sp) / float64(l) / float64(l)}
		bands, cost := v.minimum()
		j, count, four := v.terms()
		fmt.Printf("%d,%d,%d,%d,%.9f,%.9f,%t,%d,%s,%d,%t,%d,%d,%d,%d,%d,%.12f,%d,%.12f,%.12f,%.12f,%.12f\n",
			m, l, k, f, v.r, v.spare/v.r, d > 0, whole, s.Bound().FloatString(12), n, s.Certified(n),
			len(upper), len(few), len(more), depthplan.Calls(root), len(root), stripRate(s, root), bands, cost, j, count, four)
	}
	stripGrid(emit)
}

func stripGrid(emit func(m, l, k int, f int64)) {
	for _, l := range []int{8, 32, 64, 128} {
		for _, r := range []int{2, 4, 5, 6, 7, 8, 12, 16, 32, 64, 96, 128, 256, 512, 1024} {
			m := l * r
			for _, k := range []int{1024, 1536, 2048, 3072} {
				for _, factor := range []int64{4, 5, 6} {
					emit(m, l, k, int64(m)*int64(l)*factor/2)
				}
			}
		}
	}
}
