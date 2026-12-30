package factorgrid

import (
	"math/bits"
	"testing"
)

// Directly enumerate C and C-e for the marginal of every point.
// The production code uses three moments and a halving table instead.
func slowCenterScores(c *centerCompiler, alive uint64) [64]int64 {
	count := make(map[uint64]int)
	for _, side := range [][]centerLabel{c.rows, c.cols} {
		for _, r := range side {
			for z := r.mask; ; z = (z - 1) & r.mask {
				count[z]++
				if z == 0 {
					break
				}
			}
		}
	}
	pop := bits.OnesCount64
	scale := func(s int) int64 {
		n := int64(1)
		for n*n < int64(s+1) {
			n *= 2
		}
		return n
	}
	level := func(t uint64) int64 {
		if t == 0 {
			return 0
		}
		j := 0
		for int64(count[t]) > scale(pop(t))<<j {
			j++
		}
		return int64(24-j%12) * 4 / (1 << (j / 12))
	}
	var scores [64]int64
	for side, z := range [][]centerLabel{c.rows, c.cols} {
		own, other := c.p, c.q
		if side == 1 {
			own, other = other, own
		}
		for _, l := range z {
			r := l.mask & alive
			if r == 0 {
				continue
			}
			var sum int64
			v, u := pop(r), pop(l.mask)
			ell := u - v
			b := scale(u)
			w := int64(ell+1) << ((13*ell + 15) / 16)
			for t := r; t != 0; t = (t - 1) & r {
				delta := int64(l.offset - 2*(pop((own^t)&other)-pop(own&other)))
				for m := t; m != 0; m &= m - 1 {
					i := bits.TrailingZeros64(m)
					cost := 128 * w * (b*b + delta*delta) * (level(t) - level(t&^(uint64(1)<<i))) / b
					scores[i] += cost
					sum += cost
				}
			}
			for m := r; m != 0; m &= m - 1 {
				scores[bits.TrailingZeros64(m)] -= sum / (1 << (bits.Len(uint(v)) - 1))
			}
		}
	}
	return scores
}

func TestCenterLevelChoice(t *testing.T) {
	for _, e := range centerSamples(96) {
		c, err := startCenter(e.x, e.y, e.p, e.q, e.f, CenterLimits{})
		if err != nil {
			t.Fatal(err)
		}
		labels := c.levelLabels()
		scratch := make([]centerMoments, 1<<c.delta.depth)
		order := c.levelOrder()
		alive := centerSupport(c.rows) | centerSupport(c.cols)
		slots := alive
		for alive != 0 {
			want := slowCenterScores(c, alive)
			var scores [64]int64
			for j := range labels {
				labels[j].score(&scores, 1, scratch)
			}
			if scores != want {
				t.Fatal("marginals", alive, scores, want)
			}
			var choice uint64
			for m := alive; m != 0; m &= m - 1 {
				if scores[bits.TrailingZeros64(m)] <= 0 {
					choice = m & -m
					break
				}
			}
			if choice == 0 || int(order[bits.TrailingZeros64(choice)]) != bits.Len64(slots)-1 {
				t.Fatal("order", scores, choice, alive, slots, order)
			}
			for j := range labels {
				if labels[j].active&choice != 0 {
					labels[j].drop(choice)
				}
			}
			alive &^= choice
			slots &^= uint64(1) << (bits.Len64(slots) - 1)
		}
		if bits.OnesCount64(centerPermute(^uint64(0), order)) != 64 {
			t.Fatal("permutation")
		}
		e.compile(t, CenterGuided)
	}
}

func TestCenterLevelEdges(t *testing.T) {
	for j := 0; j <= 27; j++ {
		n := 1 << (j + 1)
		if got, want := centerLevelValue(1, n), uint8(24-j%12)<<(2-j/12); got != want {
			t.Fatal(j, got, want)
		}
	}
	if centerLevelValue(0, 3) != 0 {
		t.Fatal("root")
	}
	e := centerMixed()
	p := e.compile(t, CenterGuided)
	limit := p.Compiled()
	if _, err := CompileCentered(e.x, e.y, e.p, e.q, e.f, CenterGuided, limit); err != nil {
		t.Fatal(err)
	}
	t.Log("price, counts, work and compiler budget", p.CutPrice(), p.Stats(), p.WorkLen(), limit)
	all := []uint64{^uint64(0)}
	if _, err := CompileCentered(all, all, 0, 0, e.f, CenterGuided, CenterLimits{}); err != ErrCenterLimit {
		t.Fatal("unbounded")
	}
}
