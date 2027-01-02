package main

type prefixStep struct {
	begin, end, peak int
	rule             prefixRule
}

// Take the longest admissible next interval. A larger end cannot reduce
// either the support or the proposed radius. With growing radii, taking
// the longest interval need not minimize the total number of calls.
func prefixSteps(a []int8, m, k int, fixed, mixed, shortcut bool) []prefixStep {
	if m < 1 || k < 1 || k > prefixMax || len(a) != m*k {
		panic("prefix input")
	}
	return prefixSchedule(a, m, k, fixed, mixed, shortcut, make([]prefixRule, k+1), make([]prefixStep, 0, 64))
}

func prefixSchedule(a []int8, m, k int, fixed, mixed, shortcut bool, rules []prefixRule, steps []prefixStep) []prefixStep {
	rules[0] = prefixRule{}
	steps = steps[:0]
	for i := 1; i <= k; i++ {
		t := i
		if fixed {
			t = k
		}
		rules[i] = prefixChoice(t, mixed, shortcut)
	}
	for at := 0; at < k; {
		end := prefixEnd(a, m, k, at, rules)
		if end <= at || len(steps) >= 64 {
			panic("prefix history capacity")
		}
		peak := prefixPeak(a, m, k, at, end)
		steps = append(steps, prefixStep{at, end, peak, rules[end]})
		at = end
	}
	return steps
}

func prefixEnd(a []int8, m, k, at int, rules []prefixRule) int {
	end := min(k, at+prefixCap)
	for i := range m {
		w := 0
		for l, x := range a[i*k+at : i*k+end] {
			if x != 0 {
				w++
			}
			if w > rules[at+l+1].limit(rules[at]) {
				end = at + l
				break
			}
		}
	}
	return end
}

func prefixPeak(a []int8, m, k, at, end int) int {
	peak := 0
	for i := range m {
		w := 0
		for _, x := range a[i*k+at : i*k+end] {
			if x != 0 {
				w++
			}
		}
		peak = max(peak, w)
	}
	return peak
}
