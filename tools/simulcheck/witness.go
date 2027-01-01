package main

import "math/bits"

// The ordinary multiplier proves zero. The wider one also removes a
// second possible aggregate C whenever |C|<=m^(g-1), in particular
// when a single middle carry is +1 or -1.
func checkCoefficient(t, m, b int, wide bool) int {
	target := t - 1
	if wide {
		target += t / m
	}
	return (target + b - 1) / b
}

type supportStats struct {
	attempts, byWeight, certified, intersections, words int
}

// Use a cap valid for a fixed row and column. Rows beyond the actual
// height stand for the zeros at the end of an incomplete left triple.
func (p *overlapMasks) bound(j, row, col int) int {
	if row >= len(p.weight) {
		return 0
	}
	return min(p.weight[row], p.columns[j][col])
}

// Each missing bit of the smaller support lowers the certified cap by
// one. A prefix of the bit string is enough as soon as it reaches goal.
func (p *overlapMasks) trim(j, row, col, goal int, st *supportStats) int {
	upper := p.bound(j, row, col)
	if upper == 0 || upper <= goal {
		return upper
	}
	st.intersections++
	w := p.words
	a, b := p.a[row*w:][:w], p.b[j][col*w:][:w]
	if p.weight[row] > p.columns[j][col] {
		a, b = b, a
	}
	for i, x := range a {
		st.words++
		upper -= bits.OnesCount64(x.nonzero &^ b[i].nonzero)
		if upper <= goal {
			break
		}
	}
	return upper
}

// Re-check only the inequalities that the column-independent caps
// failed. A false result forces a direct calculation of the packet.
// The same proof works with the three digit positions on either side.
func (p *overlapMasks) certify(j int, rows, cols [3]int, b, m int, raw, digits bool, z, r, s int, st *supportStats) bool {
	st.attempts++
	start := st.words
	if raw {
		if oddAbs(z) > (1<<24)-512 {
			return false
		}
		var u [3]int
		for i := range u {
			u[i] = p.bound(j, rows[i], cols[i])
		}
		excess := u[0] + b*(u[1]+b*u[2]) + oddAbs(z) - (1 << 25)
		for i := 2; i >= 0 && excess > 0; i-- {
			c := [3]int{1, b, b * b}[i]
			goal := u[i] - (excess+c-1)/c
			v := p.trim(j, rows[i], cols[i], goal, st)
			excess -= (u[i] - v) * c
		}
		if excess > 0 {
			return false
		}
	}
	if digits {
		low, mid := m*b-1-oddAbs(r), m*b-m-oddAbs(s)
		if p.trim(j, rows[0], cols[0], low, st) > low || p.trim(j, rows[1], cols[1], mid, st) > mid {
			return false
		}
	}
	if start == st.words {
		st.byWeight++
	}
	st.certified++
	return true
}
