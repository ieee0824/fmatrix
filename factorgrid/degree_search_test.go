package factorgrid

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func TestDegreeSearch(t *testing.T) {
	count := 0
	for k := 2; k <= 12; k++ {
		for r := 1; r <= k/2; r++ {
			for s := 1; s <= k/2; s++ {
				d := min(r, s)
				for mask := uint64(1); mask < uint64(2)<<d; mask++ {
					p, err := CompileDegrees(k, r, s, degreeWeights(d, mask))
					if err != nil {
						t.Fatal(err)
					}
					count += verifyDegreeChoice(t, p, true, p.WithWorkLimit)
				}
			}
		}
	}
	for _, q := range [][3]int{{15, 7, 7}, {16, 7, 8}, {16, 8, 8}} {
		k, r, s := q[0], q[1], q[2]
		p, e := CompileDegrees(k, r, s, degreeWeights(r, (uint64(2)<<r)-1))
		if e != nil {
			t.Fatal(e)
		}
		count += verifyDegreeChoice(t, p, true, p.WithWorkLimit)
	}
	t.Log("all-partition thresholds", count)
}

func TestDegreeCrossing(t *testing.T) {
	for _, s := range [][6]int{
		{12, 5, 6, 910, 25339, 26907},
		{12, 6, 6, 910, 32267, 35907},
		{16, 7, 8, 14513, 584513, 614834},
	} {
		k, r, h, limit := s[0], s[1], s[2], s[3]
		mask := uint64(62) << (r - 5)
		if k == 12 {
			mask = 62
		}
		w := degreeWeights(r, mask)
		a, err := CompileDegrees(k, r, h, w)
		if err != nil {
			t.Fatal(err)
		}
		p, err := a.WithWorkLimit(limit)
		q, err2 := a.Consecutive(limit)
		if err != nil || err2 != nil || p.Stats().Additions != s[4] || q.Stats().Additions != s[5] {
			t.Fatal(s, err, err2, p, q)
		}
		verifyDegreePartition(t, p, w, 3)
		verifyDegreePartition(t, q, w, 3)
		better, e := q.WithWorkLimit(limit)
		if e != nil || better.Stats() != p.Stats() {
			t.Fatal("replanning", s, e)
		}
		if k == 12 {
			if !slices.Equal(p.Passes(), []uint64{26, 36}) {
				t.Fatal(p.Passes())
			}
			g := p.Passes()
			clear(g)
			if p.Passes()[0] != 26 {
				t.Fatal("aliased partition")
			}
		}
	}
}
func TestDegreeCopiesSearch(t *testing.T) {
	rng := rand.New(rand.NewPCG(294, 82))
	a, r, c := crossFixture(rng, 10, 4, 5, []uint64{2, 4, 7, 3, 12}, 9, 21)
	l, err := RecognizeLayers(a, len(r), len(c))
	if err != nil {
		t.Fatal(err)
	}
	for mask := uint64(1); mask < 32; mask++ {
		w := degreeWeights(4, mask)
		p, e := l.CompileDegreeProfile(w)
		if e != nil {
			t.Fatal(e)
		}
		verifyDegreeChoice(t, p, true, p.WithWorkLimit)
		verifyDegreeChoice(t, p, false, p.Consecutive)
		bound := 0
		degreeSchedules(p, true, func(q *DegreePlan) {
			if len(q.passes) > 1 && (bound == 0 || q.work < bound) {
				bound = q.work
			}
		})
		if bound != 0 {
			q, e := p.WithWorkLimit(bound)
			if e != nil {
				t.Fatal(e)
			}
			checkArithmetic(t, betweenReference(10, 4, 5, w, l.rows, l.cols), p.Rows(), p.Cols(), rng, q)
		}
	}
	z, _ := CompileDegrees(12, 6, 6, make([]int64, 7))
	if q, e := z.WithWorkLimit(0); e != nil || q.WorkLen() != 0 {
		t.Fatal(e)
	}
	if _, e := z.WithWorkLimit(-1); e != ErrShape {
		t.Fatal(e)
	}
}
