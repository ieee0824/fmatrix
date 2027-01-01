package main

import "math"

// Keep the primary observation in the final high output until the
// split. The three outputs can reconstruct it in a proven interval.
type envelopeRow struct {
	marginTriple
	full, gate, span int
	lower, upper     float64
}
type envelopePlan struct {
	groups []envelopeRow
	left   []float32
	masks  *overlapMasks
	n      int
}
type envelopeStats struct {
	marginStats
	entries, high int
	blocks        int
}

func envelopeBounds(t marginTriple) (full, gate int) {
	b, c := t.radix.low, t.radix.middle
	// If |q| <= gate, monotonicity at +/-(gate+1)*b*c proves that
	// the observation is in the exact reconstruction interval.
	gate = ((1<<24)-512)/(b*c) - 1
	full = min(t.s, t.limits.raw/(1+b+b*c), t.limits.low, t.limits.mid, gate)
	return
}

// For each fixed left row, a fresh uniform ternary column gives the
// sum of W independent uniform trits. Read the tails needed by the
// groups while computing one symmetric distribution at a time.
func (p *envelopePlan) chooseSpans(k int) {
	byWeight := make([][]int, k+1)
	for i, t := range p.groups {
		for _, row := range t.row {
			w := p.masks.weight[row]
			byWeight[w] = append(byWeight[w], i)
		}
	}
	prob, tail := make([]float64, k+2), make([]float64, k+2)
	prob[0] = 1
	for w, groups := range byWeight {
		if w > 0 {
			zero := (prob[0] + 2*prob[1]) / 3
			next := 0.0
			for i := w; i >= 1; i-- {
				prob[i], next = (prob[i-1]+prob[i]+next)/3, prob[i]
			}
			prob[0] = zero
		}
		if len(groups) == 0 {
			continue
		}
		tail[w] = 0
		for i := w - 1; i >= 0; i-- {
			tail[i] = tail[i+1] + 2*prob[i+1]
		}
		for _, i := range groups {
			t := &p.groups[i]
			v := min(1, tail[min(w, t.full)])
			t.lower, t.upper = max(t.lower, v), min(1, t.upper+v)
		}
	}
	for i := range p.groups {
		t := &p.groups[i]
		// The geometric midpoint limits the ideal work ratio to sqrt(3).
		estimate := math.Sqrt(t.lower) * math.Sqrt(t.upper)
		best := math.Inf(1)
		for _, width := range [...]int{64, 128, 256, 512, 1024, p.n} {
			if width > p.n {
				continue
			}
			price := 4*float64(1+(p.n-1)/width) + envelopeExpected(estimate, width, p.n)
			if price < best {
				best, t.span = price, width
			}
		}
	}
}

func envelopeExpected(prob float64, width, n int) float64 {
	hit := func(w int) float64 {
		if w == 0 || prob <= 0 {
			return 0
		}
		if prob >= 1 {
			return 1
		}
		return -math.Expm1(float64(w) * math.Log1p(-prob))
	}
	rem := n % width
	return float64(n-rem)*hit(width) + float64(rem)*hit(rem)
}

func (p *marginPlan) overwrite(k, n int) *envelopePlan {
	v := &envelopePlan{groups: make([]envelopeRow, len(p.groups)), left: p.left, masks: p.masks, n: n}
	for i, t := range p.groups {
		h := len(p.groups)
		if t.row != [3]int{i, i + h, i + 2*h} {
			panic("in-place requires fixed planes")
		}
		full, gate := envelopeBounds(t)
		v.groups[i] = envelopeRow{marginTriple: t, full: full, gate: gate}
	}
	if len(v.groups) != 0 {
		v.chooseSpans(k)
	}
	return v
}

// The fast path already overwrote the raw observation. If it cannot
// be recovered exactly, recompute the affected three dots once.
func (p *envelopePlan) recover(t envelopeRow, lo, mid, hi []float32, j, start, step int, st *envelopeStats) {
	st.rescans++
	st.entries += 1 + (len(lo)-1)/step
	m, x, y, z := p.masks, t.row[0], t.row[1], t.row[2]
	b, c := t.radix.low, t.radix.middle
	for pos := 0; pos < len(hi); pos += step {
		v := hi[pos]
		col := start + pos
		q := int(v)
		direct := oddAbs(q) > t.gate
		raw := 0
		if direct {
			st.high++
		} else {
			raw = int(lo[pos]) + b*(int(mid[pos])+c*q)
			if oddAbs(raw) > t.limits.raw {
				st.wide++
				cap := m.columns[j][col]
				u0, u1, u2 := min(m.weight[x], cap), min(m.weight[y], cap), min(m.weight[z], cap)
				excess := u0 + b*(u1+c*u2) + oddAbs(raw) - (1 << 25)
				if excess > 0 {
					target := u2 - (excess+b*c-1)/(b*c)
					var piece supportStats
					direct = m.trim(j, z, col, target, &piece) > target
					st.overlap++
					st.words += piece.words
				}
			}
		}
		if direct {
			st.direct += 3
			lo[pos], mid[pos], hi[pos] = float32(m.direct(j, x, col)), float32(m.direct(j, y, col)), float32(m.direct(j, z, col))
			continue
		}
		if oddAbs(int(lo[pos])) <= t.limits.low && oddAbs(int(mid[pos])) <= t.limits.mid {
			continue
		}
		st.possible++
		a := m.read(raw, b, j, x, col, &st.marginStats)
		rem := (raw - a) / b
		d := m.read(rem, c, j, y, col, &st.marginStats)
		lo[pos], mid[pos], hi[pos] = float32(a), float32(d), float32((rem-d)/c)
	}
}
