package corner

import "testing"

func linkedSignal(x []int32) []linkedInterval {
	var src []level
	for i, v := range x {
		if v == 0 {
			continue
		}
		if i == 0 || v != x[i-1] {
			src = append(src, level{from: int32(i)})
		}
		src[len(src)-1].to = int32(i) + 1
	}
	return linkIntervals(src, make([]int, 1))
}

type pathCounts struct{ left, right, single, odd, steps int }

func evaluateCenters(a, b []linkedInterval) (s pathCounts) {
	for side := range 2 {
		for i, x := range a {
			last := -1
			for j, y := range b {
				if x.containsStart(y.from, side == 0) {
					last = j
				}
			}
			if last < 0 {
				continue
			}
			if side == 0 {
				s.left++
			} else {
				s.right++
			}
			score := scoreCenter(a, b, i, last, side == 0)
			if score.optional {
				s.single++
			}
			if score.oddHead {
				s.odd++
			}
			s.steps += score.steps
		}
		a, b = b, a
	}
	return
}

func TestChainIdentity(t *testing.T) {
	var total pathCounts
	for k, q := 1, 3; k <= 6; k, q = k+1, q*3 {
		signals := make([][]int32, q)
		links := make([][]linkedInterval, q)
		for i := range q {
			s := make([]int32, k)
			for j, v := 0, i; j < k; j, v = j+1, v/3 {
				s[j] = int32(v%3 - 1)
			}
			signals[i] = s
			links[i] = linkedSignal(s)
		}
		for i, x := range signals {
			for j, y := range signals {
				s := evaluateCenters(links[i], links[j])
				h, r, c, _ := overlapMatrix(x, y)
				rank := smallRank(h, r, c)
				if s.steps != s.single || 2*(s.left+s.right-rank) != s.single+s.odd {
					t.Fatal(x, y, s, rank)
				}
				total.left += s.left
				total.right += s.right
				total.single += s.single
				total.odd += s.odd
				total.steps += s.steps
			}
		}
	}
	if total != (pathCounts{990228, 255336, 152572, 121180, 152572}) {
		t.Fatal(total)
	}
}

func TestOddRunsMatter(t *testing.T) {
	cuts := func(src ...int) []linkedInterval {
		x := make([]int32, 9)
		v := int32(1)
		for i := range x {
			if len(src) != 0 && i == src[0] {
				v = -v
				src = src[1:]
			}
			x[i] = v
		}
		return linkedSignal(x)
	}
	x := evaluateCenters(cuts(1, 3, 4, 7), cuts(2, 5, 6, 8))
	y := evaluateCenters(cuts(1, 3, 6, 7), cuts(2, 4, 5, 8))
	if x != (pathCounts{4, 3, 4, 2, 4}) || y != (pathCounts{4, 3, 4, 0, 4}) {
		t.Fatal(x, y)
	}
}
