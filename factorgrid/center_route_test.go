package factorgrid

import (
	"math/rand/v2"
	"slices"
	"testing"
)

// Check each path and representative against regrouping all surviving
// suffixes after removing one more coordinate.
func verifyCenterRoute(t *testing.T, z []centerLabel, k int) (int, int) {
	c := centerCompiler{budget: linearMax}
	a := c.route(z)
	if a == nil {
		t.Fatal("budget")
	}
	active, merges := 0, 0
	type key struct {
		mask  uint64
		shift int
	}
	for s := 0; s <= k; s++ {
		first := make(map[key]int)
		var inc []int
		for i, x := range z {
			v := key{x.mask >> s, x.offset}
			_, seen := first[v]
			if !seen {
				first[v] = i
			}
			if seen != (int(a.merge[i]) < s) {
				t.Fatal(z, s, i, "alive")
			}
			if s == k || seen {
				continue
			}
			active++
			if v.mask&1 != 0 {
				inc = append(inc, i)
			}
			if int(a.merge[i]) == s {
				merges++
				dst := a.target[i]
				if dst < 0 || dst >= i || int(a.merge[dst]) <= s || z[dst].offset != x.offset ||
					z[dst].mask>>(s+1) != x.mask>>(s+1) {
					t.Fatal("target", z, s, i, dst)
				}
			}
		}
		if a.live[s] != len(first) || s < k && !slices.Equal(inc, a.at(s)) {
			t.Fatal("step", z, s, inc)
		}
		if s < k {
			selected := centerSelected(z, a.at(s), s)
			for j, v := range selected {
				p := z[inc[j]]
				if v.mask != p.mask>>(s+1)<<(s+1) || v.offset != p.offset {
					t.Fatal("tail", v, s)
				}
			}
		}
	}
	return active, merges
}

func TestCenterRoutes(t *testing.T) {
	if !testing.Short() {
		active, merged := 0, 0
		for f := 1; f < 1<<16; f++ {
			var z []centerLabel
			for i := range 16 {
				if f>>i&1 != 0 {
					z = append(z, centerLabel{mask: uint64(i)})
				}
			}
			a, b := verifyCenterRoute(t, z, 4)
			active += a
			merged += b
		}
		if active != 1293824 || merged != 458753 {
			t.Fatal(active, merged)
		}
		t.Log("four-coordinate families, live keys and merges", 65535, active, merged)
	}
	rng := rand.New(rand.NewPCG(0x331, 0x478))
	for range 100 {
		var z []centerLabel
		for j := range 60 {
			a := rng.Uint64()
			if j%3 == 0 {
				a = (a & 15) | 1<<63
			}
			z = append(z, centerLabel{mask: a, offset: rng.IntN(7) - 4})
		}
		z, _ = centerGroups(z, ^uint64(0))
		verifyCenterRoute(t, z, 64)
	}
}
