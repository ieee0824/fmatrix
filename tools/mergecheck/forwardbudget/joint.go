package main

const impossible int64 = 1 << 60

func emptyCost(n int) []int64 {
	x := make([]int64, n+1)
	for i := range x {
		x[i] = impossible
	}
	return x
}

// Join exact leaf counts. Counts above n are discarded; projecting
// onto any nonempty subinterval cannot raise the three bounds.
func join(dst, left, right []int64, fee int64) {
	n := len(dst) - 1
	for i := 1; i < n; i++ {
		if left[i] == impossible {
			continue
		}
		for j := 1; i+j <= n; j++ {
			if v := left[i] + right[j] + fee; v < dst[i+j] {
				dst[i+j] = v
			}
		}
	}
}

// Minimum extra budget for each leaf count under caps P <= p and W <= w.
// For a committed child list the index is 2*maximumSuffix + delta,
// where delta is zero or one. The next prefix cap is w-maximumSuffix-delta.
func jointCost(n, degree, p, w int) []int64 {
	size := (w + 1) * (w + 1)
	at := func(a, b int) int { return a*(w+1) + b }
	leaf := emptyCost(n)
	leaf[1] = 0
	prev := make([][]int64, size)
	for i := range prev {
		prev[i] = leaf
	}
	old := prev
	for h := 1; h <= p; h++ {
		now := make([][]int64, size)
		for a := 0; a <= w; a++ {
			for b := 0; b <= w; b++ {
				if a == 0 || b == 0 {
					now[at(a, b)] = leaf
					continue
				}
				cost := emptyCost(n)
				cost[1] = 0
				fr := make([][]int64, 2*w+2)
				for x := 0; x < a; x++ {
					fr[2*x] = prev[at(x, b)]
				}
				for m := 2; m <= degree; m++ {
					next := make([][]int64, len(fr))
					for idx, left := range fr {
						if left == nil {
							continue
						}
						M := idx / 2
						y := minInt(b-1, w-M-(idx&1))
						if y < 0 {
							continue
						}
						for x := 0; x <= a; x++ {
							join(cost, left, prev[at(x, y)], extra(m))
							if m == degree || x == a {
								continue
							}
							k := 2*M + 1
							if x > M {
								k = 2 * x
							}
							if next[k] == nil {
								next[k] = emptyCost(n)
							}
							join(next[k], left, old[at(x, y)], 0)
						}
					}
					fr = next
				}
				now[at(a, b)] = cost
			}
		}
		old, prev = prev, now
	}
	return prev[at(w, w)]
}

// Binary-only capacity, clamped at n. Here P is the true forward ratio.
func binaryCapacity(n, p, w int) int {
	size := (w + 1) * (w + 1)
	at := func(a, b int) int { return a*(w+1) + b }
	prev := make([]int, size)
	for i := range prev {
		prev[i] = 1
	}
	for h := 1; h <= p; h++ {
		now := make([]int, size)
		for a := 0; a <= w; a++ {
			for b := 0; b <= w; b++ {
				best := 1
				for x := 0; x < a && b > 0; x++ {
					y := minInt(b-1, w-x)
					best = maxInt(best, prev[at(x, b)]+prev[at(a, y)])
				}
				now[at(a, b)] = minInt(n, best)
			}
		}
		prev = now
	}
	return prev[at(w, w)]
}
