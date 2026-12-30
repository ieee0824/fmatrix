package factorgrid

import (
	"math/bits"
	"math/rand/v2"
	"slices"
	"testing"
)

// Rebuild every rule after each simultaneous round. Use full release
// intervals, without condensing the two directional predicates.
func referenceRounds(d int, g []pairGuard) []int {
	time := make([]int, d)
	prefix, delta := make([]int, d+1), make([]int, d+1)
	for step := 1; ; step++ {
		clear(delta)
		for k := 1; k < d; k++ {
			prefix[k+1] = prefix[k]
			if time[k] != 0 {
				prefix[k+1]++
			}
		}
		for _, x := range g {
			if prefix[x.last+1] == prefix[x.first] {
				delta[x.lo]++
				delta[x.hi+1]--
			}
		}
		total := 0
		changed := false
		for k := 1; k < d; k++ {
			total += delta[k]
			if time[k] == 0 && total == 0 {
				time[k] = step
				changed = true
			}
		}
		if !changed {
			return time
		}
	}
}
func verifyRounds(t *testing.T, d int, g []pairGuard) {
	t.Helper()
	want := referenceRounds(d, g)
	for _, w := range []int{1, 2, 3, 7, bits.Len(uint(d)), 17, bits.UintSize - 1} {
		u := peelLayout(d, w)
		time, q := u.rounds(g)
		if !slices.Equal(time, want) {
			t.Fatal(d, w, g, time, want)
		}
		prev := 0
		seen := make([]bool, d)
		for _, k := range q {
			if seen[k] || time[k] < prev || time[k] == 0 {
				t.Fatal(k, d, w, time, q)
			}
			prev = time[k]
			seen[k] = true
		}
		for k := 1; k < d; k++ {
			if seen[k] != (want[k] > 0) {
				t.Fatal(k, d, w)
			}
		}
	}
}
func TestMergeGuardWaves(t *testing.T) {
	rng := rand.New(rand.NewPCG(931, 535))
	for trial := range 700 {
		d := 1 + rng.IntN(301)
		g := randomGuards(rng, d, rng.IntN(2*d))
		if trial%3 == 0 {
			for i, x := range g {
				if x.first < x.lo {
					x.first = max(x.first, x.lo-2)
				}
				if x.last > x.hi {
					x.last = min(x.last, x.hi+3)
				}
				g[i] = x
			}
		}
		verifyRounds(t, d, g)
	}
	for d := 2; d <= 4; d++ {
		var all []pairGuard
		for lo := 1; lo < d; lo++ {
			for hi := lo; hi < d; hi++ {
				for i := 1; i < lo; i++ {
					all = append(all, pairGuard{lo, hi, i, hi})
				}
				for j := hi + 1; j < d; j++ {
					all = append(all, pairGuard{lo, hi, lo, j})
				}
			}
		}
		for mask := 0; mask < 1<<len(all); mask++ {
			var g []pairGuard
			for j, x := range all {
				if mask>>j&1 != 0 {
					g = append(g, x)
				}
			}
			verifyRounds(t, d, g)
		}
	}
}

func TestMergeSerialWaves(t *testing.T) {
	const d = 65537
	for _, backward := range []bool{false, true} {
		g := make([]pairGuard, 0, d-2)
		for k := 2; k < d; k++ {
			x := pairGuard{k, k, k - 1, k}
			if backward {
				x = pairGuard{d - k, d - k, d - k, d - k + 1}
			}
			g = append(g, x)
		}
		rnd, q := newPeelIndex(d).rounds(g)
		if len(q) != d-1 {
			t.Fatal(len(q))
		}
		for k := 1; k < d; k++ {
			want := k
			if backward {
				want = d - k
			}
			if rnd[k] != want || q[want-1] != k {
				t.Fatal(backward, k, rnd[k], q[want-1])
			}
		}
	}
}
