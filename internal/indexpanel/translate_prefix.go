//go:build !armprobe || translateprobe

package indexpanel

import "math/bits"

// Prefix-only alternative to the full suffix index. z[i] measures the
// untruncated match of step-apart differences with the start. Clip only
// when choosing an interval. Clipping inside the Z recurrence is wrong.
func shiftPrefix(x []shiftMask, step int) []uint16 {
	n := max(0, len(x)-step)
	z := make([]uint16, len(x))
	l, r := 0, 0
	for t := 1; t < n; t++ {
		j := 0
		if t < r {
			j = min(int(z[t-l]), r-t)
		}
		for t+j < n && shiftChange(x[j], x[j+step]) == shiftChange(x[t+j], x[t+j+step]) {
			j++
		}
		z[t] = uint16(j)
		if t+j > r {
			l, r = t, t+j
		}
	}
	return z
}

// One bit per possible prefix length. A bit identifies a new minimum
// when scanning suffix costs in increasing order of position. Pushing a
// smaller index can only delete an initial part of this list. Two levels
// summarize nonempty words. At most 1024+16+1 words for 65535 rows.
type shiftMinima struct {
	leaf   []uint64
	middle [16]uint64
	top    uint64
}

func (v *shiftMinima) push(dp []shiftPrice, u int) {
	w := shiftEndScore(dp, u)
	for v.top != 0 {
		i := bits.TrailingZeros64(v.top)
		j := i*64 + bits.TrailingZeros64(v.middle[i])
		first := j*64 + bits.TrailingZeros64(v.leaf[j])
		if !w.less(shiftEndScore(dp, first)) {
			break
		}
		v.leaf[j] &= v.leaf[j] - 1
		if v.leaf[j] == 0 {
			v.middle[i] &= v.middle[i] - 1
			if v.middle[i] == 0 {
				v.top &= v.top - 1
			}
		}
	}
	j := u >> 6
	v.leaf[j] |= 1 << (u & 63)
	v.middle[j>>6] |= 1 << (j & 63)
	v.top |= 1 << (j >> 6)
}

// Precondition: a pushed position is <= last. Return the rightmost
// minimum so tied records favor longer blocks, as in the deque.
func (v *shiftMinima) end(last int) int {
	j := last >> 6
	if w := v.leaf[j] & (^uint64(0) >> (63 - (last & 63))); w != 0 {
		return 64*j + bits.Len64(w) - 1
	}
	i := j >> 6
	w := v.middle[i] & ((uint64(1) << (j & 63)) - 1)
	if w == 0 {
		i = bits.Len64(v.top&((uint64(1)<<i)-1)) - 1
		w = v.middle[i]
	}
	j = i*64 + bits.Len64(w) - 1
	return j*64 + bits.Len64(v.leaf[j]) - 1
}

// A suffix of a prefix reference need not reference a prefix. Thus the
// longest endpoint is not monotone here. One predecessor index suffices
// for both periods: query period two before inserting t+2, then one.
func shiftPrefixes(x []shiftMask, choice []shiftMatch) shiftPrice {
	m := len(x)
	z := [2][]uint16{shiftPrefix(x, 1), shiftPrefix(x, 2)}
	dp := make([]shiftPrice, m+1)
	minima := shiftMinima{leaf: make([]uint64, 1+(m>>6))}
	for t := m - 1; t >= 0; t-- {
		dp[t] = shiftLiteralPrice(x[t]).plus(dp[t+1])
		choice[t].length = 1
		for step := 2; step >= 1; step-- {
			if step == 1 && t+2 <= m {
				minima.push(dp, t+2)
			}
			if t <= step || z[step-1][t] == 0 {
				continue
			}
			last := t + min(t, int(z[step-1][t])+step)
			u := minima.end(last)
			c, cost := shiftPriceOf(x, t, shiftMatch{length: uint16(u - t), flags: byte(step-1) * shiftTwo}, true)
			if total := cost.plus(dp[u]); total.less(dp[t]) {
				dp[t] = total
				choice[t] = c
			}
		}
	}
	return dp[0]
}
