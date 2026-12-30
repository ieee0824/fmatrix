package main

import (
	"bytes"
	"encoding/csv"
	"math/bits"
	"strconv"
	"testing"
)

// The number of independent choices at one q-way group is Catalan(q-1).
var catalan = [...]int{1, 1, 2, 5, 14, 42, 132, 429, 1430}

func countComparisons(d int, widths []int) int {
	n := 1
	for _, b := range widths {
		for i := 0; i < d; i += b {
			n *= catalan[min(b, d-i)-1]
		}
		d = (d + b - 1) / b
	}
	return n
}

func TestPhysicalGames(t *testing.T) {
	var cases, sources, pairs [2]int
	fractional := 0
	for d := 2; d <= maxActive; d++ {
		all := trees(0, d)
		seen := make(map[tree]bool)
		for _, v := range all {
			if seen[v] {
				t.Fatalf("duplicate tree for d=%d", d)
			}
			seen[v] = true
			for i, mask := range v.inside[:d-1] {
				if mask&v.above[i] != 1<<i {
					t.Fatalf("incorrect diagonal for d=%d, cut=%d", d, i+1)
				}
				for j, other := range v.inside[:d-1] {
					if (other>>i)&1 != (v.above[i]>>j)&1 {
						t.Fatalf("inconsistent ancestor masks at %d, %d", i, j)
					}
				}
			}
		}
		if len(seen) != catalan[d-1] {
			t.Fatalf("d=%d: %d sources", d, len(seen))
		}
		for _, p := range schedules(d, true) {
			group := 0
			if p.width == 0 {
				group = 1
			}
			allowed := comparisons(all, d, p.levels)
			if n := countComparisons(d, p.levels); n != len(allowed) {
				t.Fatalf("d=%d %v: expected %d trees, got %d", d, p.levels, n, len(allowed))
			}
			cases[group]++
			pairs[group] += len(all) * len(allowed)
			_, err := certify(all, allowed, d, p, func(r result) error {
				sources[group]++
				if r.bound%r.mass != 0 {
					fractional++
				}
				return nil
			})
			if err != nil {
				t.Fatalf("d=%d widths=%v: %v", d, p.levels, err)
			}
		}
	}
	if cases != [2]int{36, 14} || sources != [2]int{15521, 10319} ||
		pairs != [2]int{3478896, 86363} || fractional != 1168 {
		t.Fatalf("cases=%v sources=%v pairs=%v fractional=%d", cases, sources, pairs, fractional)
	}
}

func TestPrimalAndDual(t *testing.T) {
	// A single comparison row with unequal entries distinguishes max-min
	// from the reverse game. The second example requires randomization.
	for _, tc := range []struct {
		A            []row
		wantN, wantD int64
	}{
		{[]row{{2, 1}}, 2, 1},
		{[]row{{2, 1}, {1, 2}}, 3, 2},
		{[]row{{2, 1}, {1, 1}}, 1, 1},
	} {
		p := solve(tc.A, 2)
		mass, err := verify(tc.A, 2, p)
		if err != nil || p.bound*tc.wantD != mass*tc.wantN {
			t.Fatalf("A=%v proof=%v mass=%d err=%v", tc.A, p, mass, err)
		}
	}
	A := []row{{2, 1}, {1, 2}}
	for _, bad := range []proof{
		{x: row{1, 1}, y: []int64{0, 2}, bound: 3}, // primal fails
		{x: row{2, 0}, y: []int64{1, 1}, bound: 3}, // dual fails
		{x: row{2, 2}, y: []int64{1, 1}, bound: 3}, // unequal masses
		{x: row{1, 1}, y: []int64{-1, 3}, bound: 3},
	} {
		if _, err := verify(A, 2, bad); err == nil {
			t.Fatalf("accepted invalid certificate %+v", bad)
		}
	}
}

func TestOutput(t *testing.T) {
	for _, each := range []bool{false, true} {
		var buf bytes.Buffer
		if err := run(&buf, 4, false, each); err != nil {
			t.Fatal(err)
		}
		records, err := csv.NewReader(&buf).ReadAll()
		want := 6
		if each {
			want = 20 // 1 + 2*2 + 3*5
		}
		if err != nil || len(records) != want+1 || len(records[0]) != 12 {
			t.Fatalf("csv rows=%d err=%v", len(records), err)
		}
		for _, rec := range records[1:] {
			n, _ := strconv.Atoi(rec[6])
			d, _ := strconv.Atoi(rec[7])
			b, _ := strconv.Atoi(rec[8])
			s, _ := strconv.Atoi(rec[9])
			if n <= 0 || d <= 0 || n*s != d*b || rec[10] == "" || rec[11] == "" {
				t.Fatalf("invalid CSV record %v", rec)
			}
		}
	}
}

// scanCost explicitly charges both scans from every physical cut of
// a comparison tree. A point is visible when it sets a strict record.
func scanCost(w tree, priority, left, right []int) int {
	value := 0
	for s, mask := range w.inside[:len(priority)-1] {
		lo, hi := bits.TrailingZeros16(mask), bits.Len16(mask)
		top := -1
		for j := s; j >= lo; j-- {
			if priority[j] > top {
				top = priority[j]
				value += right[j]
			}
		}
		top = -1
		for j := s + 1; j <= hi; j++ {
			if priority[j] > top {
				top = priority[j]
				value += left[j]
			}
		}
	}
	return value
}

func visibleCost(priority, left, right []int) int {
	value := 0
	for i := 0; i+1 < len(priority); i++ {
		value += right[i] + left[i+1]
		top := priority[i+1]
		for j := i + 2; j < len(priority); j++ {
			if top < priority[i] && top < priority[j] {
				value += min(right[i], left[j])
			}
			top = max(top, priority[j])
		}
	}
	return value
}

func TestVisiblePairs(t *testing.T) {
	checks := 0
	for n := 2; n <= 5; n++ {
		all := trees(0, n)
		priority, left, right := make([]int, n), make([]int, n), make([]int, n)
		for i := range priority {
			priority[i] = i
		}
		var permute func(int)
		permute = func(i int) {
			if i < n {
				for j := i; j < n; j++ {
					priority[i], priority[j] = priority[j], priority[i]
					permute(i + 1)
					priority[i], priority[j] = priority[j], priority[i]
				}
				return
			}
			for mask := 0; mask < 1<<(2*n-2); mask++ {
				for j := 0; j+1 < n; j++ {
					left[j+1] = mask >> (2 * j) & 1
					right[j] = mask >> (2*j + 1) & 1
				}
				want := n*n + 1
				for _, w := range all {
					want = min(want, scanCost(w, priority, left, right))
				}
				if got := visibleCost(priority, left, right); got != want {
					t.Fatalf("priority=%v L=%v R=%v formula=%d scan=%d", priority, left, right, got, want)
				}
				checks++
			}
		}
		permute(0)
	}
	if checks != 32360 {
		t.Fatalf("%d visibility cases", checks)
	}
}
