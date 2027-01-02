package main

import (
	"fmt"
	"math"
	"math/big"

	"fmatrix/internal/depthplan"
)

// Descriptive leading term only. All certificates in showFrontier
// come from downward-rounded rational numbers, never from this formula.
func oneReadLimit(f, lambda float64) (u, phi float64) {
	if f < 2 || lambda <= 0 {
		panic("one-read limit domain")
	}
	a := f - 1
	x := 1 / a
	// Solve the monotone derivative instead of subtracting two
	// nearly equal numbers in the root formula at large f.
	lo, hi := 0.0, 1.0/3
	for range 60 {
		m := (lo + hi) / 2
		if math.Log1p((1-2*m)*x)-2*math.Log1p(-m*x) < x {
			lo = m
		} else {
			hi = m
		}
	}
	u = min(lambda, (lo+hi)/2)
	phi = -f/2*math.Log1p(-2*u/f) + u + u*math.Log1p((1-2*u)*x) +
		2*(a-u)*math.Log1p(-u*x) + (lambda-u)*x
	return
}

func lowerCalls(x *big.Rat) int {
	var n, r big.Int
	n.QuoRem(x.Num(), x.Denom(), &r)
	if r.Sign() > 0 {
		n.Add(&n, big.NewInt(1))
	}
	return int(n.Int64())
}

// Use exactly the dimensions in column-turns.csv. No elapsed times.
func showFrontier() {
	fmt.Println("rows,cols,k,words,whole,once,corner,frontier,staircase,previous,raised,wide,threshold,crossing,previous_ceiling,raised_ceiling,wide_ceiling,upper,certified,leading")
	stripGrid(func(m, w, k int, f int64) {
		s := depthplan.Shape{Rows: m, Cols: w, Inner: k, Words: f}
		p := int((f - int64(m)*int64(w)) / int64(m+w))
		whole := 1 + (k-1)/p
		once := 0
		for _, v := range s.Once(whole) {
			once += len(v.Depths)
		}
		old, b := s.ExpansionBound(), s.DepthBound()
		corner := len(s.Corner(whole))
		front := len(s.Frontier(corner))
		// Use the original wide histogram to pick the crossing.
		stair := len(s.Staircase(max(1, old.WideAt)))
		best := min(once, front, stair)
		la, lb, lw := lowerCalls(old.Any), lowerCalls(b.Any), lowerCalls(b.Wide)
		if b.Any.Cmp(old.Any) < 0 || b.Wide.Cmp(b.Any) < 0 || lw > best ||
			front > corner || corner > whole || once > whole || best <= 0 {
			panic(fmt.Sprint("bound mismatch ", s, old, b, once, front, stair))
		}
		_, phi := oneReadLimit(float64(f)/(float64(m)*float64(w)), float64(k)/float64(m))
		fmt.Printf("%d,%d,%d,%d,%d,%d,%d,%d,%d,%s,%s,%s,%d,%d,%d,%d,%d,%d,%t,%.8f\n",
			m, w, k, f, whole, once, corner, front, stair, old.Any.FloatString(9), b.Any.FloatString(9), b.Wide.FloatString(9), b.Threshold, b.AnyAt, la, lb, lw, best, lb == best, phi*float64(m)/float64(w))
	})
}
