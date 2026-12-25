package rowspan

import (
	"math/bits"
	"math/rand/v2"
	"testing"
)

// Forward tiling oracle. No endpoint pruning, residue arithmetic on
// covered counts, or constant-fee relaxation. Recompute the true price at
// every prefix. At each cut keep the all-exception path and two groups
// (ending in a dense block or outside) of five exception classes each.
func tiledReference(mask []uint32, width, step int, obj Objective) chainScore {
	type entry struct {
		score chainScore
		d, e  int
	}
	var ring [9][11]entry
	ring[0][0].score = directChain(0, 0, 0)
	for x := 0; x < (width+7)&^7; x += step {
		cell := bits.OnesCount32((mask[x/32] >> uint(x%32)) & uint32(1<<uint(step)-1))
		add := func(cut, d, h, e int, dense bool) {
			key := 0
			if h != 0 {
				key = 1
				if e != 0 {
					key += 1 + e%4
				}
				if dense {
					key += 5
				}
			}
			q := directChain(d, h, e)
			old := &ring[cut%9][key]
			if old.score.ins == 0 || preferable(q, old.score, obj) {
				*old = entry{q, d, e}
			}
		}
		for j, t := range ring[x%9] {
			if t.score.ins == 0 {
				continue
			}
			add(x+step, t.d, t.score.count, t.e+cell, false)
			if x+8 <= (width+7)&^7 {
				h := t.score.count
				if j < 6 {
					h++
				}
				add(x+8, t.d+1, h, t.e, true)
			}
		}
		ring[x%9] = [11]entry{}
	}
	row := ring[((width+7)&^7)%9]
	best := row[0].score
	for _, v := range row {
		if v.score.ins > 0 && preferable(v.score, best, obj) {
			best = v.score
		}
	}
	return best
}

func TestChainReference(t *testing.T) {
	var s ChainSolver
	var a [ChainWidth / 32]uint32
	rng := rand.New(rand.NewPCG(25120031, 302947))
	for j := range 12000 {
		n := rng.IntN(225) + 1
		if j%20 == 0 {
			n = 1 + rng.IntN(4096)
		}
		m := a[:(n+31)/32]
		clear(m)
		for i := 0; i < n; {
			l := min(n-i, rng.IntN(40)+1)
			threshold := []int{0, 1, 4, 5, 6, 7, 8}[rng.IntN(7)]
			for x := i; x < i+l; x++ {
				if rng.IntN(8) < threshold {
					m[x/32] |= 1 << uint(x%32)
				}
			}
			i += l
		}
		for _, step := range []int{1, 2} {
			for _, obj := range []Objective{Loops, Bytes} {
				q, err := s.Select(n, step, m, obj)
				if err != nil {
					t.Fatal(err)
				}
				have := auditChain(t, q, m, n, step)
				if want := tiledReference(m, n, step, obj); have != want {
					t.Fatalf("n=%d step=%d obj=%d mask=%x got=%+v expected=%+v", n, step, obj, m, q, want)
				}
			}
		}
	}
}
