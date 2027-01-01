package main

import "fmt"

// DEPTH_BOUND.md uses 2F=5ml and 2S=3ml. Exact arithmetic for
// the specified finite ranges, not arbitrary command line sizes.
type depthRate struct {
	num, den           int64
	cut, first, second int64
}

func (r depthRate) less(t depthRate) bool { return r.num*t.den < r.den*t.num }

func depthPlan(m, l int64) (best depthRate) {
	if l < 1 || m < l || m > 10000 || m*l < 2 {
		panic("depth reference dimensions")
	}
	p := 3 * m * l / (2 * (m + l))
	best = depthRate{1, p, 0, p, 0}
	for b := int64(1); b < m; b++ {
		a := (5*m*l - 2*b*l) / (2 * (b + l))
		c := 3 * m * l / (2 * (m - b + l))
		next := depthRate{a + c, a * c, b, a, c}
		if next.less(best) {
			best = next
		}
	}
	return
}

func depthTranspose(m, l int64, t depthRate) bool {
	for b := int64(1); b < l; b++ {
		a := (5*m*l - 2*b*m) / (2 * (b + m))
		c := 3 * m * l / (2 * (l - b + m))
		if (a+c)*t.den < a*c*t.num {
			return false
		}
	}
	return true
}

func depthEasy(m, l int64, t depthRate) bool {
	bonus := int64(1)
	if m <= 6*l {
		bonus = 2
	}
	return 2*(5*m+(5+bonus)*l)*t.den >= 15*m*l*t.num
}

// Relax tilings to ordered lists of rectangular areas for the
// remaining shapes. At least three areas must be used here.
// Downward rounding is safe only on the lower-bound side.
func depthAreas(m, l int64, t depthRate) bool {
	if m > 329 || l > 31 || m < l || l < 1 {
		panic("depth area reference dimensions")
	}
	const unit int64 = 1 << 38
	const inf int64 = 1 << 60
	need := (unit*t.num + t.den - 1) / t.den
	n := m * l
	edge := make([]int64, n+1)
	for x := int64(1); x <= m; x++ {
		for y := int64(1); y <= l; y++ {
			a := x * y
			if edge[a] == 0 || x+y < edge[a] {
				edge[a] = x + y
			}
		}
	}
	type tile struct{ area, edge int64 }
	var tiles []tile
	for a, e := range edge {
		if e > 0 {
			tiles = append(tiles, tile{int64(a), e})
		}
	}
	all, pair := make([]int64, n+1), make([]int64, n+1)
	pair[0] = inf
	for done := int64(1); done <= n; done++ {
		all[done], pair[done] = inf, inf
		free := 5*n - 2*done
		for _, z := range tiles {
			i := done - z.area
			if i < 0 {
				break
			}
			d := free / (2 * z.edge)
			if d == 0 {
				continue
			}
			c := unit / d
			all[done] = min(all[done], all[i]+c)
			if i > 0 {
				pair[done] = min(pair[done], all[i]+c)
			}
			if done == n && pair[i]+c < need {
				return false
			}
		}
	}
	return true
}

func depthSweep(l int64) (total, cut, area int64) {
	for m := l; m < 6*l+144; m++ {
		if m*l == 1 {
			continue
		}
		t := depthPlan(m, l)
		total++
		if t.cut > 0 {
			cut++
		}
		if m > 7*l && t.cut > 0 {
			continue
		}
		if !depthTranspose(m, l, t) {
			panic(fmt.Sprint("column cut ", m, "x", l))
		}
		if m > 7*l || !depthEasy(m, l, t) {
			area++
			if !depthAreas(m, l, t) {
				panic(fmt.Sprint("three or more rectangles ", m, "x", l))
			}
		}
	}
	return
}

func depthCeil(a, b int64) int64 { return (a + b - 1) / b }

func depthExample(m, l, k int64) {
	if m > 7*l || k < 1 || k > 1000000 {
		panic("depth example")
	}
	t := depthPlan(m, l)
	p := 3 * m * l / (2 * (m + l))
	lower := depthCeil(k*t.num, t.den)
	one := depthCeil(k, p)
	upper := depthCeil(k, t.first)
	if t.cut > 0 {
		upper += depthCeil(k, t.second)
	}
	upper = min(upper, one)
	row := t.cut
	if one == upper {
		row = 0
	}
	for b := int64(1); b < m; b++ {
		a := (5*m*l - 2*b*l) / (2 * (b + l))
		c := 3 * m * l / (2 * (m - b + l))
		if n := depthCeil(k, a) + depthCeil(k, c); n < upper {
			upper, row = n, b
		}
	}
	if lower > upper || upper > lower+1 {
		panic("bad bracket")
	}
	fmt.Printf("example,%d,%d,%d,,,,%d,%d,%d,%d,%d,%d,%d,%d\n", l, m, k, p, t.cut, t.first, t.second, one, lower, upper, row)
}

func showDepth() {
	fmt.Println("record,l,m,k,shapes,split_better,area_checks,depth,split_row,first_depth,second_depth,one_calls,lower,upper,chosen_row")
	for l := int64(1); l <= 31; l++ {
		n, b, a := depthSweep(l)
		fmt.Printf("sweep,%d,,,%d,%d,%d,,,,,,,,\n", l, n, b, a)
	}
	for _, s := range [][3]int64{
		{3, 2, 5}, {12, 2, 5}, {25, 10, 1024}, {35, 14, 1024}, {70, 28, 1024},
		{599, 100, 6017}, {600, 100, 6017}, {505, 84, 6017},
		{1440, 576, 1024}, {1440, 576, 2047}, {1440, 576, 2560}, {1440, 576, 3072},
	} {
		depthExample(s[0], s[1], s[2])
	}
}
