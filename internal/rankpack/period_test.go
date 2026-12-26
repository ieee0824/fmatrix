package rankpack

import (
	"math/rand/v2"
	"testing"
)

func checkSpaced(t *testing.T, d []uint32, w GapWitness, count int) {
	t.Helper()
	k := len(d) + 1
	a := uint32(w.Skip + 1)
	step := uint32(k) * (a + 1)
	var v []uint32
	for u := range count {
		base := uint32(u) * step
		for i := range 2 * k {
			x := base + uint32(i)
			if u == count-1 {
				if i >= k+w.Rank {
					x += uint32(w.Skip)
				}
			} else if i >= k {
				x = base + uint32(k) + uint32(i-k)*a
			}
			v = append(v, x)
		}
	}
	r, c := len(PackDistances(v, d)), consecutive(v, d)
	width := v[len(v)-1]
	before, ok := ConsecutiveGapPeriods(d, width-1)
	at, yes := ConsecutiveGapPeriods(d, width)
	if r != 2*count || c != count || !ok || !yes || at != uint64(count) || before+1 != at {
		t.Fatalf("d=%v points=%v R,C=%d,%d before=%d now=%d", d, v, r, c, before, at)
	}
}

func TestGapSpacedPeriods(t *testing.T) {
	for _, d := range [][]uint32{{3, 7, 15}, {2, 5, 10}, {3, 15, 15}, {2, 15}, {1, 255}} {
		w, ok := FirstGap(d)
		if !ok {
			t.Fatal("missing witness", d)
		}
		for count := 1; count <= 15; count++ {
			checkSpaced(t, d, w, count)
		}
	}
	rng := rand.New(rand.NewPCG(3, 7))
	hits := 0
	for it := 0; it < 10000; it++ {
		k := 3 + rng.IntN(12)
		d := make([]uint32, k-1)
		for i := range d {
			d[i] = uint32(1 + rng.IntN(5))
			if i > 0 {
				d[i] += d[i-1]
			}
		}
		m := rng.IntN(160)
		p := make([]uint32, m)
		x := uint32(0)
		for i := range p {
			x += 1 + rng.Uint32N(6)
			p[i] = x
		}
		c := consecutive(p, d)
		r := len(PackDistances(p, d))
		if r > c*int(RatioLimit(d)) {
			t.Fatalf("ratio d=%v C=%d R=%d p=%v", d, c, r, p)
		}
		if bound, ok := ConsecutiveGapPeriods(d, x); ok {
			hits++
			if uint64(r-c) > bound || r > 2*c {
				t.Fatalf("bad period d=%v p=%v", d, p)
			}
		}
	}
	if hits == 0 {
		t.Fatal("no certificates")
	}
}

func TestGapRatioManyStarts(t *testing.T) {
	for k := 3; k <= 24; k++ {
		d := make([]uint32, k-1)
		d[0] = 1
		for j := 1; j < len(d); j++ {
			d[j] = ^uint32(0)
		}
		// Every group needs a consecutive pair of positions. Use pairs
		// up to and including a possible first point of the spaced tail.
		r := (k + 1) / 2
		p := make([]uint32, k*r)
		for i := range p {
			p[i] = uint32(i + max(i-k, 0))
		}
		if int(RatioLimit(d)) != r || consecutive(p, d) != 1 || len(PackDistances(p, d)) != r {
			t.Fatalf("wrong multiplicity for k=%d", k)
		}
	}
}
