package main

import (
	"fmt"
	"math/big"
	"math/bits"
)

// Only the observed table is inspected, never the planted ordering or signs.
func orderColumns(a matrix, damage int, w *prep) ([]int, error) {
	if !a.valid() || a.rows < 2 || damage < 0 || damage > (a.rows-2)/16 {
		return nil, fmt.Errorf("ordering needs at least 16*damage+2 rows")
	}
	n := a.cols
	sign := func(pair, j, k int) int {
		w.signs++
		r, s := 2*pair, 2*pair+1
		h, l := bits.Mul64(mag(a.at(r, j)), mag(a.at(s, k)))
		h2, l2 := bits.Mul64(mag(a.at(r, k)), mag(a.at(s, j)))
		if h < h2 || h == h2 && l < l2 {
			return -1
		}
		if h == h2 && l == l2 {
			return 0
		}
		return 1
	}
	var pilot []int
	if damage > 0 {
		pilot = make([]int, 8*damage+1)
		for r := range pilot {
			pilot[r] = sign(r, 0, 1)
		}
	} else {
		for j := range n {
			if a.at(1, j) == 0 {
				return nil, fmt.Errorf("zero denominator in witness row")
			}
		}
	}
	compare := func(j, k int) int {
		w.comparisons++
		if damage == 0 {
			return sign(0, j, k)
		}
		score := 0
		for r, direction := range pilot {
			score -= direction * sign(r, j, k)
		}
		return score
	}
	// A fixed merge schedule terminates even on inconsistent votes.
	order := identity(n)
	buf := make([]int, n)
	var merge func(int, int)
	merge = func(l, r int) {
		if r-l < 2 {
			return
		}
		mid := l + (r-l)/2
		merge(l, mid)
		merge(mid, r)
		i, j := l, mid
		for k := l; k < r; k++ {
			if j == r || i < mid && compare(order[i], order[j]) < 0 {
				buf[k] = order[i]
				i++
			} else {
				buf[k] = order[j]
				j++
			}
		}
		copy(order[l:r], buf[l:r])
	}
	merge(0, n)
	for k := 1; k < n; k++ {
		if compare(order[k-1], order[k]) >= 0 {
			return nil, fmt.Errorf("ambiguous column order at %d", k)
		}
	}
	return order, nil
}

type point [3]int64
type normal [3]big.Int

func candidate(a, b point, w *prep) *normal {
	w.pairs++
	v := new(normal)
	var left, right, tmp big.Int
	for i := range 3 {
		j, k := (i+1)%3, (i+2)%3
		v[i].Mul(left.SetInt64(a[j]), right.SetInt64(b[k]))
		tmp.Mul(left.SetInt64(a[k]), right.SetInt64(b[j]))
		v[i].Sub(&v[i], &tmp)
		if v[i].Sign() == 0 {
			return nil
		}
	}
	return v
}

func onPlane(v *normal, q point, w *prep) bool {
	w.dotTests++
	var z, val, tmp big.Int
	for i := range 3 {
		z.Add(&z, tmp.Mul(&v[i], val.SetInt64(q[i])))
	}
	return z.Sign() == 0
}

func samePlane(u, v *normal, w *prep) bool {
	w.planeKeys++
	var a, b big.Int
	for i := 1; i < 3; i++ {
		a.Mul(&u[0], &v[i])
		b.Mul(&v[0], &u[i])
		if a.Cmp(&b) != 0 {
			return false
		}
	}
	return true
}

func fitPlane(rows []point, linear bool, w *prep) *normal {
	ok := func(v *normal) bool {
		count := 0
		for _, q := range rows {
			if onPlane(v, q, w) {
				count++
			}
		}
		return count > len(rows)/2
	}
	if !linear {
		for i := 0; i+1 < len(rows); i += 2 {
			v := candidate(rows[i], rows[i+1], w)
			if v != nil && ok(v) {
				return v
			}
		}
		return nil
	}
	// More than 1/6 of the generated planes are correct under the
	// promise. Misra-Gries with five slots, then exact verification.
	var keep [5]*normal
	var freq [5]int
	push := func(v *normal) {
		if v == nil {
			return
		}
		free := -1
		for i, p := range keep {
			if freq[i] == 0 {
				free = i
			} else if samePlane(v, p, w) {
				freq[i]++
				return
			}
		}
		if free >= 0 {
			keep[free], freq[free] = v, 1
			return
		}
		for i := range freq {
			freq[i]--
		}
	}
	for start := 0; start < len(rows); start += 3 {
		end := min(len(rows), start+3)
		for i := start; i < end; i++ {
			for k := i + 1; k < end; k++ {
				push(candidate(rows[i], rows[k], w))
			}
		}
	}
	for i, v := range keep {
		if freq[i] > 0 && ok(v) {
			return v
		}
	}
	return nil
}

// Derive signed ratios over the rationals, then the smallest integral
// representative with positive first component. On a promised input each
// column has an unaltered nonzero and each scale is at most 2^63.
func inferScales(a matrix, order []int, d, damage int, method string, w *prep) ([]scalar, error) {
	m, n := a.rows, a.cols
	if !a.valid() || len(order) != n || m < 2 || damage < 0 || damage > (m-2)/6 {
		return nil, fmt.Errorf("invalid dimensions for plane inference")
	}
	width := m
	if method != "all" {
		if method != "pairs" && method != "five" {
			return nil, fmt.Errorf("unknown plane method %q", method)
		}
		if d < 0 || d > (m-2-6*damage)/4 {
			return nil, fmt.Errorf("need at least 4*d+6*damage+2 rows")
		}
		width = 4*d + 6*damage + 2
	}
	rows := make([]point, width)
	rel := make([]big.Rat, n)
	rel[0].SetInt64(1)
	var previous big.Rat
	for j := 0; j < n-2; j++ {
		for i := range width {
			rows[i] = point{a.at(i, order[j]), a.at(i, order[j+1]), a.at(i, order[j+2])}
		}
		v := fitPlane(rows, method != "pairs", w)
		if v == nil {
			return nil, fmt.Errorf("no majority plane at window %d", j)
		}
		var first, second big.Rat
		var top, bottom big.Int
		top.Lsh(&v[0], 1)
		first.SetFrac(top.Neg(&top), &v[1])
		second.SetFrac(top.Neg(&v[1]), bottom.Lsh(&v[2], 1))
		w.ratios += 2
		if j == 0 {
			rel[1].Set(&first)
		} else if first.Cmp(&previous) != 0 {
			return nil, fmt.Errorf("conflicting scale ratios at %d", j)
		}
		previous.Set(&second)
		rel[j+2].Mul(&rel[j+1], &second)
		w.ratProducts++
		if rel[j+2].Num().BitLen() > 64 || rel[j+2].Denom().BitLen() > 64 {
			return nil, fmt.Errorf("scale ratios exceed input bounds at %d", j)
		}
	}
	var den, g, tmp big.Int
	den.SetInt64(1)
	for j := 1; j < n; j++ {
		q := rel[j].Denom()
		g.GCD(nil, nil, &den, q)
		den.Mul(den.Quo(&den, &g), q)
		w.lcms++
		if !den.IsUint64() || den.Uint64() > 1<<63 {
			return nil, fmt.Errorf("denominator exceeds input bound at %d", j)
		}
	}
	scale := make([]scalar, n)
	for j := range n {
		tmp.Quo(&den, rel[j].Denom())
		tmp.Mul(&tmp, rel[j].Num())
		neg := tmp.Sign() < 0
		tmp.Abs(&tmp)
		if !tmp.IsUint64() || tmp.Sign() == 0 || tmp.Uint64() > 1<<63 {
			return nil, fmt.Errorf("invalid recovered scale at %d", j)
		}
		scale[j] = withSign(tmp.Uint64(), neg)
	}
	return scale, nil
}
