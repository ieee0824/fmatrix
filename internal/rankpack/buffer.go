package rankpack

import "sort"

// FreeCount returns the maximum number of distinct integer points in [0,width]
// containing no valid group. A group x[0] < ... < x[h] is valid when
// x[j]-x[0] <= limits[j-1] for every j in 1..h. Limits must be nondecreasing.
// For a group of size one even a singleton is valid, so the answer is zero.
//
// For h > 0 this takes O(h^3) time and O(h) space, independent of width.
func FreeCount(limits []uint32, width uint32) uint64 {
	h, w := uint64(len(limits)), uint64(width)
	if h == 0 {
		return 0
	}
	impossible := h > w
	for i, d := range limits {
		if i > 0 && d < limits[i-1] {
			panic("rankpack: decreasing distance limits")
		}
		if uint64(d) < uint64(i)+1 {
			impossible = true
		}
	}
	if impossible {
		return w + 1
	}

	// T(n) is the minimum span of n points without a group. With n > h
	// the first point must fail at some rank j, giving the recurrence
	// T(n) = min_j (T(n-j) + span_j), span_j = limits[j-1]+1.
	// The lower bounds are attained together at the points -T(i), i=1..n.
	// T(n)-(n-1) is the minimum cost to cover at least n-h units with
	// steps of size j and cost span_j-j. Drop dominated shorter steps.
	type step struct{ size, span uint64 }
	var choices []step
	var period step
	for j := h; j > 0; j-- {
		span := uint64(limits[j-1]) + 1
		if len(choices) > 0 {
			last := choices[len(choices)-1]
			if span-j >= last.span-last.size {
				continue
			}
		}
		s := step{j, span}
		choices = append(choices, s)
		// Minimize span/j, breaking ties toward the smaller period.
		// The products fit because j <= width and span <= 2^32.
		if period.size == 0 || span*period.size <= period.span*j {
			period = s
		}
	}

	// For p=period.size and n > p*(h-1), a cover of n+p-h uses
	// at least p steps. Some nonempty subsequence has total size a
	// multiple of p (prefix sums modulo p). Replacing it with p-steps
	// cannot raise cost. Removing or appending one such step proves
	// T(n+p) = T(n) + period.span. Thus p*h terms suffice.
	p := period.size
	t := make([]uint64, h)
	for i := range t {
		t[i] = uint64(i) // T(1)..T(h)
	}
	done := h
	for done < p*h {
		repeats := true
		for i := uint64(0); i < h; i++ {
			next := w + 1
			for _, s := range choices {
				next = min(next, t[(i+h-s.size)%h]+s.span)
			}
			if next > w {
				return done + i
			}
			repeats = repeats && next == t[(i+h-p)%h]+period.span
			t[i] = next
		}
		done += h
		// A full block of h matches propagates by the recurrence.
		if repeats {
			break
		}
	}

	last := t[h-p:]
	cycles := (w - last[0]) / period.span
	remaining := w - cycles*period.span
	inPeriod := sort.Search(len(last), func(i int) bool { return last[i] > remaining })
	return done - p + cycles*p + uint64(inPeriod)
}
