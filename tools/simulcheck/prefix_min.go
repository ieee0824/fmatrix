package main

// prefixMinimum finds the fewest legal calls with the same radius function
// and the same depth cap as prefixSteps. It is a post-study diagnostic.
// Each breadth-first layer of reachable endpoints is an interval. Within
// a plateau of the old radius, moving the start right can only help, so
// evaluate the last point of each plateau intersecting the new layer.
func prefixMinimum(a []int8, m, k int, fixed, mixed, shortcut bool) ([]prefixStep, int) {
	if m < 1 || k < 1 || k > prefixMax || len(a) != m*k {
		panic("prefix input")
	}
	rules := make([]prefixRule, k+1)
	for i := 1; i <= k; i++ {
		t := i
		if fixed {
			t = k
		}
		rules[i] = prefixChoice(t, mixed, shortcut)
	}
	var cuts []int
	probes := 0
	for left, right := 0, 0; right < k; {
		at, end := -1, right
		for s := left; s <= right; s++ {
			if s < right && rules[s].half == rules[s+1].half {
				continue
			}
			probes++
			// Prefer the latest cut if several starts attain the same endpoint.
			if t := prefixEnd(a, m, k, s, rules); t >= end && t > right {
				at, end = s, t
			}
		}
		if at < 0 {
			panic("empty prefix layer")
		}
		cuts = append(cuts, at)
		left, right = right+1, end
	}
	cuts = append(cuts, k)
	out := make([]prefixStep, len(cuts)-1)
	for i := range out {
		l, r := cuts[i], cuts[i+1]
		out[i] = prefixStep{l, r, prefixPeak(a, m, k, l, r), rules[r]}
	}
	return out, probes
}
