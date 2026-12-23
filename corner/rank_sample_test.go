package corner

import (
	"math"
	"math/rand/v2"
	"testing"
)

func TestRankTickets(t *testing.T) {
	r := rand.New(rand.NewPCG(2552, 94321))
	var tickets, matrices uint64
	for trial := range 650 {
		m, n, k := 1+r.IntN(8), 1+r.IntN(7), 1+r.IntN(15)
		u, v := make([]int32, m*k), make([]int32, n*k)
		for _, src := range [][]int32{u, v} {
			for i := range src {
				src[i] = int32(r.IntN(3) - 1)
			}
		}
		a, _ := Pack(u, m, k)
		b, _ := Pack(v, k, n)
		x, xe := levels(timeOrder(a.data, k), m, k)
		y, ye := levels(b.data, n, k)
		stats, err := CountIncidence(a, b)
		if err != nil {
			t.Fatal(err)
		}
		check := func(x []level, xe []int, y []level, tie bool, count uint64) {
			want := make(map[[2]int]bool)
			for i, l := range x {
				last := make(map[int32]int)
				for j, r := range y {
					if (l.from < r.from || tie && l.from == r.from) && r.from < l.to {
						last[r.owner] = j
					}
				}
				for _, j := range last {
					want[[2]int{i, j}] = true
				}
			}
			if uint64(len(want)) != count {
				t.Fatal(trial, len(want), count)
			}
			order := make([]uint64, count)
			for i := range order {
				order[i] = uint64(i)
			}
			stream := ticketStream{list: order, count: count}
			stream.advance()
			selectCenters(x, xe, y, tie, make([]int, max(m, n)), make(latestTree, len(y)), &stream, 0, func(i, j int) {
				key := [2]int{i, j}
				if !want[key] {
					t.Fatal(trial, "missing or repeated ticket", i, j)
				}
				delete(want, key)
			})
			if len(want) != 0 || stream.done != count {
				t.Fatal(trial, len(want), stream.done)
			}
		}
		check(x, xe, y, true, stats.Left)
		check(y, ye, x, false, stats.Right)
		h := stats.Left + stats.Right
		next := h
		// Draw once per ticket in reverse order, then repeat each exactly
		// once to check sampling with replacement and duplicate sorting.
		s, err := SampleRank(a, b, max(1, 2*int(h)), func(total uint64) uint64 {
			if total != h || h == 0 {
				t.Fatal(total, h)
			}
			if next == 0 {
				next = h
			}
			next--
			return next
		})
		p, _ := PrepareStars(a, b)
		rank, err2 := p.MulWithRank(make([]int64, m*n), make([]StarSlot, p.WorkLen()))
		if err != nil || err2 != nil || s.Incidence != stats || s.Steps != uint64(s.Optional) ||
			s.Draws != 2*int(h) || 4*(h-rank) != uint64(s.Optional+s.OddHeads) ||
			math.Abs(s.Estimate()-float64(rank)) > 1e-8 {
			t.Fatal(trial, err, err2, s, rank)
		}
		tickets += h
		matrices++
	}
	t.Logf("%d matrices, %d distinct tickets", matrices, tickets)
}

func TestRankSampleErrors(t *testing.T) {
	a, _ := Pack([]int32{1, 0, 0}, 1, 3)
	b, _ := Pack([]int32{0, 1, 0}, 3, 1)
	if s, err := SampleRank(a, b, 1, nil); err != nil || s.Draws != 0 || s.Estimate() != 0 {
		t.Fatal(s, err)
	}
	if _, err := SampleRank(nil, b, 1, nil); err != ErrShape {
		t.Fatal(err)
	}
	b, _ = Pack([]int32{1, 1, 0}, 3, 1)
	if _, err := SampleRank(a, b, 0, nil); err != ErrSample {
		t.Fatal(err)
	}
	if _, err := SampleRank(a, b, 1, nil); err != ErrSample {
		t.Fatal(err)
	}
	if _, err := SampleRank(a, b, 1, func(h uint64) uint64 { return h }); err != ErrSample {
		t.Fatal(err)
	}
}

func TestRankSampleLarge(t *testing.T) {
	const q = 65536
	e, f := make([]Entry, q), make([]Entry, q)
	for i := range q {
		e[i] = Entry{int32(i), 0, 1}
		f[i] = Entry{0, int32(i), 1}
	}
	a, _ := New(q, 1, e)
	b, _ := New(1, q, f)
	r := rand.New(rand.NewPCG(19, 20261224))
	s, err := SampleRank(a, b, 512, r.Uint64N)
	if err != nil || s.Estimate() != 1<<32 || s.Steps != 0 || s.Left != 1<<32 || s.Right != 0 {
		t.Fatal(s, err)
	}
}
