package factorgrid

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func TestTrainReplayPrices(t *testing.T) {
	g := rand.New(rand.NewPCG(739, 188))
	for range 240 {
		m, d, width := 1+g.IntN(17), 2+g.IntN(10), 1+g.IntN(5)
		a, x := trainFuzzData(g, m, d, width)
		fee := uint32(g.IntN(4))
		var terms []mergeEntry
		var rows int
		for i := range m {
			n := len(terms)
			for j, v := range a[i*d : (i+1)*d] {
				if v != 0 {
					terms = append(terms, mergeEntry{j, rows, v})
				}
			}
			if len(terms) != n {
				rows++
			}
		}
		origin := make([]int, d)
		for j := range origin {
			origin[j] = j
		}
		z := newTrainSweep(terms, origin, rows, x, width, &MergeTrainStats{})
		splits := make([]int, d*d)
		for l := 0; l < d; l++ {
			for r := l + 2; r <= d; r++ {
				splits[l*d+r-1] = l + 1 + g.IntN(r-l-1)
			}
		}
		checked := 0
		z.replay(splits, fee, func(q trainNode) {
			s := trainOracle(a, x, m, d, width, q.l, q.t, q.r)
			price := 2*(s.left+s.right) - s.result - s.cancel + s.static*int64(fee)
			if price != q.price {
				t.Fatalf("A=%v x=%v m=%d d=%d width=%d node %+v direct %d", a, x, m, d, width, q, price)
			}
			checked++
		})
		if checked != d-1 {
			t.Fatal("lost node", checked)
		}
	}
}

func TestTrainRecheck(t *testing.T) {
	// All three first-pass witnesses cost more than their combination.
	a := []int64{-1, -1, -1, -1, -1, -1, -2, 0, 2, -2, -1, 0}
	x := []int64{
		0, 2, 0, -1, 0, -2, 2, 0, 0, 0, 1, 0,
		2, 0, -2, 2, 0, 2, 2, 0, -2, -2, -1, -1,
	}
	opt := MergeTrainOptions{Mode: TrainBounds, Recheck: 1}
	_, s, err := CompileMergeTrain(a, 2, 6, x, 4, opt)
	if err != nil || s.Rechecks != 1 || s.Price != 49 || s.BestSingle != 50 || s.Lower != 47 {
		t.Fatal("failed recombination", s, err)
	}
	opt.Checks = s.Checks - 1
	if _, _, err := CompileMergeTrain(a, 2, 6, x, 4, opt); err != ErrMergeLimit {
		t.Fatal(err)
	}
	for _, v := range []MergeTrainOptions{
		{Mode: TrainBounds, Recheck: -1}, {Mode: TrainExact, Recheck: 1},
		{Mode: TrainLinear, Recheck: 1}, {Mode: TrainAuto, Recheck: 1},
	} {
		if _, _, err := CompileMergeTrain(a, 2, 6, x, 4, v); err != ErrShape {
			t.Fatal(v, err)
		}
	}
	opt.Checks = 0
	opt.Recheck = 6
	_, s, err = CompileMergeTrain(a, 2, 6, x, 4, opt)
	if err != nil || !s.Exact() || s.Price != 49 || s.Rechecks >= 6 {
		t.Fatal(s, err)
	}
}

func TestTrainRecheckCertificates(t *testing.T) {
	g := rand.New(rand.NewPCG(5872, 43))
	for trial := range 145 {
		m, d, width := 1+g.IntN(11), 1+g.IntN(6), 1+g.IntN(4)
		a, x := trainFuzzData(g, m, d, width)
		if trial%5 == 0 {
			for j := range d {
				if j%3 == 0 {
					for i := range m {
						a[i*d+j] = 0
					}
				}
			}
		}
		fee := []uint32{0, 1, 1<<32 - 1}[trial%3]
		opt := trainAll(a, x, m, d, width, 0, d, fee)
		best := opt[0].cost
		for _, q := range opt {
			best = min(best, q.cost)
		}
		for _, mode := range []MergeTrainMode{TrainBounds, TrainRuns} {
			var lower uint64
			var prev uint64 = 1<<64 - 1
			for _, n := range []int{1, 2, 5} {
				p, s, err := CompileMergeTrain(a, m, d, x, width, MergeTrainOptions{Mode: mode, Static: fee, Recheck: n})
				if err != nil || s.Lower > best || s.Price < best || s.Price != s.Upper || s.Price > s.BestSingle ||
					s.Price > prev || s.Lower < lower || s.Price*5 > s.Lower*6 || s.Rechecks > min(s.Active, n) {
					t.Fatalf("trial %d bound %d best %d prev %d got %+v err %v", trial, lower, best, prev, s, err)
				}
				lower, prev = s.Lower, s.Price
				out := make([]int64, m*width)
				stats, e := p.NewWorker().Mul(out, x, width, FlowPositive)
				if e != nil || !slices.Equal(out, flowOracle(a, x, m, d, width)) ||
					stats.Edges != s.Edges || stats.Adds != s.Adds || stats.Cancelled != s.Cancelled {
					t.Fatal("chosen plan", s, stats, e)
				}
			}
		}
	}
}
