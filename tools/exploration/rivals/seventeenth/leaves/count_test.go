package main

import (
	"math/bits"
	"os"
	"testing"
)

// Count rooted types once, keeping the two deficit labels unordered and
// all other roots unlabeled. Graph IDs of different mark counts never mix.
func TestCountDeficitTwo(t *testing.T) {
	hi := 13
	if os.Getenv("FMATRIX_COUNT16") == "1" {
		hi = 16
	}
	for n := 3; n <= hi; n++ {
		grouped := [6]map[graphID]bool{}
		for i := range grouped {
			grouped[i] = map[graphID]bool{}
		}
		namedConcentrated(n, func(g graph, x int) { grouped[0][canonical(g, 1<<x)] = true })
		index := 1
		pair := func(g graph, a, b int) { grouped[index][canonical(g, 1<<a|1<<b)] = true }
		diameterThree(n, pair)
		index++
		regularTriangleFree(n, pair)
		sporadicTriangleFree(n, pair)
		marks := func(g graph, mask int) { grouped[index][canonical(g, mask)] = true }
		index++
		ordinaryForms(n, marks)
		index++
		bipartiteForms(n, marks)
		grouped[5] = markedForms(n)
		surplus := 0
		var byE [128]int
		var categorized [6][128]int
		if n >= 4 {
			surplus = 1
			byE[n-1]++
		}
		var counts [6]int
		all := map[graphID]bool{}
		for i, keys := range grouped {
			counts[i] = len(keys)
			for k := range keys {
				if i > 0 {
					if all[k] {
						t.Fatal("overlapping types", n, i, k)
					}
					all[k] = true
				}
				e := 0
				for _, mask := range k {
					e += bits.OnesCount16(mask)
				}
				byE[e]++
				categorized[i][e]++
			}
		}
		if n <= 10 {
			want := [...]int{3: 5, 4: 21, 5: 55, 6: 80, 7: 87, 8: 90, 9: 84, 10: 92}
			if got := len(all) + counts[0] + surplus; got != want[n] {
				t.Fatal(n, got, want[n])
			}
		}
		if n >= 11 {
			// All sparse and intermediate coefficients, including zero gaps.
			low := [6][7]int{{1, 1, 1, 4, 4, 3, 1}, {2, 0, 0, 3, 0, 0, 0}, {2, 0, 0, 9, 3, 0, 0},
				{0, 0, 0, 0, 0, 1, 1}, {0, 1, 3, 0, 5, 3, 0}, {0, 2, 0, 0, 7, 2, 0}}
			edges := [7]int{n - 1, n, n + 1, 2*n - 5, 2*n - 4, 2*n - 3, 2*n - 2}
			var expected [6][128]int
			for i, row := range low {
				for j, value := range row {
					expected[i][edges[j]] = value
				}
			}
			// Dense band: complement is a matching. Position of
			// one or two marks among the endpoints and isolated points.
			for h := 0; h <= n/2; h++ {
				e := n*(n-1)/2 - h
				if 2*h < n {
					expected[0][e]++
				}
				if h > 0 {
					expected[0][e]++
				}
				if 2*h+2 <= n {
					expected[3][e]++
				}
				if h > 0 && 2*h < n {
					expected[3][e]++
				}
				if h > 0 {
					expected[3][e]++
				}
				if h >= 2 {
					expected[3][e]++
				}
			}
			if expected != categorized {
				t.Errorf("type counts by edge count disagree at n=%d: %v", n, categorized)
			}
			want := [6]int{n + 15, 5, 14, n + 2*(n/2), 12, 11}
			if counts != want {
				t.Errorf("n=%d got %v, want %v", n, counts, want)
			}
		}
		t.Log("types", n, surplus, counts, len(all), len(all)+counts[0]+surplus, byE[n-1:n*(n-1)/2+1])
	}
}
