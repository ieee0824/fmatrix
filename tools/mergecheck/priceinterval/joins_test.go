package main

import "testing"

// Each point contributes J_i minus the common w. Inner levels have
// integral contributions on this scale. At the top compare rationals.
const joinScale = 27720 // lcm(1,...,12)

type joinValue struct {
	num, den int
}

func (a joinValue) cmp(b joinValue) int {
	return a.num*b.den - b.num*a.den
}

// Side 0 gives rho-1-w. Side 1 gives V01-w, side 2 gives V10-w,
// and side 3 gives V11-w. Numerators are in units of 1/joinScale.
func joinMaximum(j []int, side int) joinValue {
	best := joinValue{-joinScale, 1}
	for set := 1; set < 1<<len(j); set++ {
		count, adjacent, sum := 0, 0, 0
		for i, x := range j {
			if set>>i&1 == 0 {
				continue
			}
			count++
			sum += x
			adjacent += set >> (i + 1) & 1
		}
		u, v := set&1, set>>(len(j)-1)
		bonus := 2*count - 3
		if bonus < 0 {
			bonus = 0
		}
		switch side {
		case 1:
			bonus = 2*count - 1 - v
		case 2:
			bonus = 2*count - 1 - u
		case 3:
			bonus = 2*count - u - v
		}
		candidate := joinValue{sum + (bonus-adjacent)*joinScale, count}
		if candidate.cmp(best) > 0 {
			best = candidate
		}
	}
	return best
}

// A singleton is one root of the diagonal forest. Only the leftmost
// and rightmost roots can expose just one side to the top junction.
func joinGroup(start, size, w int) int {
	side := 3
	j := make([]int, size)
	for i := range j {
		j[i] = joinScale
	}
	if start == 0 {
		side = 1
		j[0] = 0
	}
	if start+size == w {
		side = 2
		j[size-1] = 0
	}
	if size == 1 {
		return j[0]
	}
	r := joinMaximum(j, side)
	if r.num%r.den != 0 {
		panic("inexact inner scale")
	}
	return r.num / r.den
}

// Join consecutive groups freely and return rho-w.
func joinTop(w int, widths ...int) joinValue {
	j := make([]int, len(widths))
	pos := 0
	for i, size := range widths {
		j[i] = joinGroup(pos, size, w)
		pos += size
	}
	if pos != w {
		panic("invalid group sizes")
	}
	r := joinMaximum(j, 0)
	r.num += r.den * joinScale
	return r
}

func joinOnes(n int) []int {
	v := make([]int, n)
	for i := range v {
		v[i] = 1
	}
	return v
}

func TestEndpointJoins(t *testing.T) {
	for w := 4; w <= 12; w++ {
		free := joinTop(w, joinOnes(w)...)
		pairs := joinOnes(w - 2)
		pairs[0], pairs[len(pairs)-1] = 2, 2
		if both := joinTop(w, pairs...); both.cmp(free) != 0 {
			t.Fatalf("w=%d both=%v free=%v", w, both, free)
		}
		if w >= 9 {
			a := (w - 1) / 2
			want := joinValue{(4*a - 3) * joinScale, a}
			if free.cmp(want) != 0 {
				t.Fatalf("w=%d free=%v want=%v", w, free, want)
			}
		}
		ties := 0
		for size := 2; size < w; size++ {
			for start := 0; start+size <= w; start++ {
				widths := joinOnes(w - size + 1)
				widths[start] = size
				got := joinTop(w, widths...)
				diff := got.cmp(free)
				endPair := size == 2 && (start == 0 || start+size == w)
				if diff < 0 || (endPair && diff != 0) || (w >= 9 && !endPair && diff == 0) {
					t.Fatalf("w=%d widths=%v got=%v free=%v", w, widths, got, free)
				}
				if diff == 0 {
					ties++
				}
			}
		}
		if w == 8 {
			got := joinTop(w, 1, 1, 2, 1, 1, 1, 1)
			if got.cmp(free) != 0 || got.cmp(joinValue{3 * joinScale, 1}) != 0 {
				t.Fatalf("w=8 inner tie=%v free=%v", got, free)
			}
		}
		t.Logf("w=%d rho-w=%d/%d ties=%d", w, free.num, free.den*joinScale, ties)
	}
}

// joinEnd checks the closed expression against every admissible way
// to prejoin either endpoint of a group of size t.
func joinEnd(t *testing.T, size int) int {
	if size == 1 {
		return 0
	}
	want := joinScale
	if size > 2 {
		want = 3*joinScale - joinScale/((size-1)/2)
	}
	for left := 0; left <= 1; left++ {
		for right := 0; right <= 1; right++ {
			n := size - left - right
			if n < 2 {
				continue
			}
			j := make([]int, n)
			for i := range j {
				j[i] = joinScale
			}
			j[0] = left * joinScale
			j[n-1] += right * joinScale
			got := joinMaximum(j, 1)
			if got.cmp(joinValue{want, 1}) != 0 {
				t.Fatalf("size=%d left=%d right=%d got=%v want=%d", size, left, right, got, want)
			}
		}
	}
	return want
}

// Return rho-w, clipped at 4. j has the same units as in joinMaximum.
// An ordinary interior singleton has coefficient joinScale.
func joinByGaps(j []int) joinValue {
	positions := []int{}
	best := joinValue{0, 1}
	for i, x := range j {
		if i == 0 || i+1 == len(j) || x != joinScale {
			positions = append(positions, i)
		}
		single := joinValue{joinScale + x, 1}
		if single.cmp(best) > 0 {
			best = single
		}
	}
	for set := 0; set < 1<<len(positions); set++ {
		sum, count := -3*joinScale, 0
		for i, pos := range positions {
			v := set >> i & 1
			sum += (j[pos] - joinScale) * v
			count += v
			if i == 0 {
				continue
			}
			u := set >> (i - 1) & 1
			gap := pos - positions[i-1] - 1
			if gap == 0 {
				sum -= u * v * joinScale
			} else {
				count += (gap - u - v + 1) / 2
			}
		}
		if count > 0 {
			value := joinValue{4*count*joinScale + sum, count}
			if value.cmp(best) > 0 {
				best = value
			}
		}
	}
	return joinClip(best)
}

func joinClip(v joinValue) joinValue {
	limit := joinValue{4 * joinScale, 1}
	if v.cmp(limit) > 0 {
		return limit
	}
	return v
}

func joinExtra(n int) int {
	if n < 3 {
		return 0
	}
	return (n - 1) * (n - 2) * (n + 3) / 6
}

func TestEndpointBudgets(t *testing.T) {
	for w := 9; w <= 12; w++ {
		end := make([]int, w)
		for i := 1; i < w; i++ {
			end[i] = joinEnd(t, i)
		}
		checked := 0
		byPrice := map[int]joinValue{}
		for cuts := 1; cuts < 1<<(w-1); cuts++ {
			var sizes []int
			prev := 0
			for i := 1; i <= w; i++ {
				if i == w || cuts>>(i-1)&1 != 0 {
					sizes = append(sizes, i-prev)
					prev = i
				}
			}
			m := len(sizes)
			ok := true
			j := make([]int, m)
			for i := 1; i+1 < m; i++ {
				if sizes[i] > 2 {
					ok = false
					break
				}
				j[i] = sizes[i] * joinScale
			}
			if !ok {
				continue
			}
			left, right := sizes[0], sizes[m-1]
			j[0], j[m-1] = end[left], end[right]
			full := joinMaximum(j, 0)
			full.num += full.den * joinScale
			full = joinClip(full)
			if gaps := joinByGaps(j); gaps.cmp(full) != 0 {
				t.Fatalf("w=%d sizes=%v full=%v gaps=%v", w, sizes, full, gaps)
			}
			checked++
			price := joinExtra(m) + joinExtra(left-2) + joinExtra(right-2)
			if old, exists := byPrice[price]; !exists || full.cmp(old) < 0 {
				byPrice[price] = full
			}
		}
		if want := [...]int{133, 221, 364, 596}[w-9]; checked != want {
			t.Fatalf("w=%d checked=%d want=%d", w, checked, want)
		}
		first := joinExtra(w) + 1
		for price, v := range byPrice {
			if v.cmp(joinValue{4 * joinScale, 1}) < 0 && price < first {
				first = price
			}
		}
		if want := [...]int{2, 2, 4, 7}[w-9]; first != want {
			t.Fatalf("w=%d first=%d want=%d", w, first, want)
		}
		t.Logf("w=%d checked=%d first=%d", w, checked, first)
		if w <= 10 {
			middle := [...]int{7, 16}[w-9]
			best := joinValue{4 * joinScale, 1}
			for budget := 0; budget <= joinExtra(w); budget++ {
				if v, ok := byPrice[budget]; ok && v.cmp(best) < 0 {
					best = v
				}
				want := joinValue{4 * joinScale, 1}
				switch {
				case budget >= joinExtra(w-2):
					want = joinValue{13 * joinScale, 4}
				case budget >= middle:
					want = joinValue{10 * joinScale, 3}
				case budget >= 2:
					want = joinValue{7 * joinScale, 2}
				}
				if best.cmp(want) != 0 {
					t.Fatalf("w=%d budget=%d best=%v want=%v", w, budget, best, want)
				}
			}
		}
	}
}
