package main

type normMode uint8

const (
	normFive normMode = iota
	normRecoded
	normRaw
	normEach
)

type normRule struct {
	digit       ladderRule
	base, parts int
}

func normChoice(k int, wider bool) normRule {
	if k < 1 || k > twistMax {
		panic("norm depth")
	}
	parts := (k + twistDepth - 1) / twistDepth
	g := 42
	if k > 4096 {
		g = 46
	}
	if wider {
		g += 2
	}
	v := newLadder(2, g)
	base := (v.q - 1) / (8 * parts) * 8
	if parts == 1 {
		base = v.q
	}
	if parts > 1 && parts*(base*(((1<<24)-1)/v.q+2)+v.q/2+2) >= (1<<24) {
		panic("norm partial sum")
	}
	return normRule{v, base, parts}
}

func (v normRule) limit(weight int, mode normMode) int {
	d := max(0, v.digit.q-weight)
	if mode == normEach {
		return d
	}
	if mode == normFive {
		return d * d
	}
	r := v.base
	if mode == normRaw {
		r = v.digit.q
	}
	return min(d*d, (r/2-1)*(r/2-1)/v.parts)
}

// The integer path does not depend on vector width or fused operations.
// It restarts using one section if the combined certificate is rejected.
func (v normRule) part(p, q, weight int) (x [5]int, ok bool) {
	n, g := v.digit.q, v.digit.g
	u, w := centeredOdd(p, n), centeredOdd(q, n)
	a, b := (p-u)/n, (q-w)/n
	t := a - g*b
	mid := centeredOdd(t, n)
	hi := (t - mid) / n
	limit := n - weight
	return [5]int{u, w, mid, b + g*hi, -hi}, max(oddAbs(u), oddAbs(w), oddAbs(mid)) < limit
}
