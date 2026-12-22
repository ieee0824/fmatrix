package lowbit

import (
	"math/bits"
	"testing"
)

// Enumerate all subsets without using the common-table ordering.
// A bit in a group denotes one of its distinct symbols.
func bestCommon(symbols, capacity int, groups []int) (saved, prefix int) {
	for p := 0; p < 1<<symbols; p++ {
		gain := -bits.OnesCount(uint(p))
		valid := true
		for _, s := range groups {
			if bits.OnesCount(uint(p|s)) > capacity {
				valid = false
				break
			}
			gain += bits.OnesCount(uint(p & s))
		}
		if valid {
			saved = max(saved, gain)
			if p&(p+1) == 0 {
				prefix = max(prefix, gain)
			}
		}
	}
	return
}

func TestSharedOrderingCounterexample(t *testing.T) {
	full := 31
	var groups []int
	for i := range 5 {
		groups = append(groups, full^(1<<i)^(1<<((i+1)%5)))
	}
	if best, prefix := bestCommon(5, 4, groups); best != 4 || prefix != 2 {
		t.Fatal(best, prefix)
	}
}

// Apply the construction to every labeled 3-regular graph on six
// vertices. Independently enumerate vertex sets and dictionary sets.
func TestSharedIndependentSets(t *testing.T) {
	const v, capacity = 6, 8
	var possible []int
	for i := 0; i < v; i++ {
		for j := 0; j < i; j++ {
			possible = append(possible, 1<<i|1<<j)
		}
	}
	graphs := 0
	for mask := 0; mask < 1<<len(possible); mask++ {
		if bits.OnesCount(uint(mask)) != 3*v/2 {
			continue
		}
		var degree [v]int
		var graph []int
		for i, e := range possible {
			if mask&(1<<i) == 0 {
				continue
			}
			graph = append(graph, e)
			for j := range v {
				degree[j] += (e >> j) & 1
			}
		}
		if degree != [v]int{3, 3, 3, 3, 3, 3} {
			continue
		}
		graphs++
		alpha := 0
		for a := 0; a < 1<<v; a++ {
			valid := true
			for _, e := range graph {
				if a&e == e {
					valid = false
					break
				}
			}
			if valid {
				alpha = max(alpha, bits.OnesCount(uint(a)))
			}
		}
		groups := make([]int, len(graph))
		for i, e := range graph {
			groups[i] = ((1 << (capacity + 1)) - 1) ^ e
		}
		saved, _ := bestCommon(capacity+1, capacity, groups)
		want := (capacity+1-v)*(len(graph)-1) + alpha*(len(graph)-4)
		if saved != want {
			t.Fatal(mask, alpha, saved, want)
		}
	}
	if graphs != 70 {
		t.Fatal("graph count", graphs)
	}
}
