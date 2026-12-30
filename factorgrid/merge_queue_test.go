package factorgrid

import (
	"math/rand/v2"
	"testing"
)

func TestMergeGuardQueue(t *testing.T) {
	rng := rand.New(rand.NewPCG(23, 706))
	for trial := range 800 {
		d := 1 + rng.IntN(122)
		var g []pairGuard
		if d >= 2 {
			for range rng.IntN(4 * d) {
				i, j := 1+rng.IntN(d-1), 1+rng.IntN(d-1)
				if i > j {
					i, j = j, i
				}
				g = append(g, pairGuard{i, j, 1 + rng.IntN(i), j + rng.IntN(d-j)})
			}
		}
		q := newGuardQueue(d, g)
		priority, lower := guardOrder(d, g)
		seen := make([]bool, d)
		live := make([]bool, len(g))
		delta := make([]int, d+1)
		needed := make([]int, d)
		for j := range live {
			live[j] = true
		}
		for step := range d - 1 {
			clear(delta)
			for j, v := range g {
				if live[j] {
					delta[v.lo]++
					delta[v.hi+1]--
				}
			}
			k, c, sum := 0, len(g)+1, 0
			for j := 1; j < d; j++ {
				sum += delta[j]
				if !seen[j] && sum < c {
					k, c = j, sum
				}
			}
			got, value := q.cut()
			if k != got || c != value || priority[k] != -step {
				t.Fatal(trial, step, d, k, c, got, value)
			}
			seen[k] = true
			needed[k] = (c + 1) / 2
			for j, v := range g {
				if v.first <= k && k <= v.last {
					live[j] = false
				}
			}
		}
		var scan func(l, h int) int
		scan = func(l, h int) int {
			if l+1 >= h {
				return 0
			}
			k := l + 1
			for j := k + 1; j < h; j++ {
				if priority[j] > priority[k] {
					k = j
				}
			}
			return max(needed[k], scan(l, k)+scan(k, h))
		}
		if want := scan(0, d); want != lower {
			t.Fatal(trial, lower, want)
		}
	}
}
