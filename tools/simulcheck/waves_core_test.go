package main

import (
	"math/bits"
	"testing"
)

// Enumerate disjoint boxes with all nonempty subsets of row, column
// and depth indices. An already visited output cell stays live.
// No chronological order or contiguous panels are prescribed.
func waveCover(v waveBoard, k, steps int) (bool, int) {
	if k*v.m*v.l > 63 || k < 1 {
		panic("small boxes only")
	}
	type move struct {
		box, xy    uint64
		temp, work int
	}
	var moves []move
	maxWork := 0
	cells := v.m * v.l
	for rows := 1; rows < 1<<v.m; rows++ {
		for cols := 1; cols < 1<<v.l; cols++ {
			var xy uint64
			for i := range v.m {
				if rows>>i&1 != 0 {
					xy |= uint64(cols) << (i * v.l)
				}
			}
			for depths := 1; depths < 1<<k; depths++ {
				d := bits.OnesCount(uint(depths))
				temp := d * (bits.OnesCount(uint(rows)) + bits.OnesCount(uint(cols)))
				if temp+bits.OnesCount64(xy) > v.limit {
					continue
				}
				var box uint64
				for z := range k {
					if depths>>z&1 != 0 {
						box |= xy << (z * cells)
					}
				}
				work := bits.OnesCount64(box)
				maxWork = max(maxWork, work)
				moves = append(moves, move{box, xy, temp, work})
			}
		}
	}
	finish := map[uint64]int{}
	for _, s := range moves {
		finish[s.box] = s.temp
	}
	all := uint64(1)<<(k*cells) - 1
	seen := map[uint64]int{}
	var solve func(uint64, uint64, int, int) bool
	solve = func(done, live uint64, left, need int) bool {
		if need == 0 {
			return true
		}
		if left*maxWork < need || seen[done] >= left {
			return false
		}
		if left == 1 {
			temp, ok := finish[all^done]
			return ok && temp+cells <= v.limit
		}
		seen[done] = left
		for _, step := range moves {
			if step.box&done != 0 || step.work+(left-1)*maxWork < need {
				continue
			}
			next := live | step.xy
			if step.temp+bits.OnesCount64(next) <= v.limit && solve(done|step.box, next, left-1, need-step.work) {
				return true
			}
		}
		return false
	}
	ok := solve(0, 0, steps, k*cells)
	return ok, len(moves)
}

func TestWavesBoards(t *testing.T) {
	var cases, moves int
	for m := 1; m <= 6; m++ {
		for l := 1; l <= m; l++ {
			for f := 2 * m * l; f <= 5*m*l; f++ {
				v := waveBoard{m, l, f}
				p := v.depth()
				if !v.optimal() || p > 3 {
					continue
				}
				for k := 1; k <= min(2*p+1, 63/(m*l)); k++ {
					c := (k + p - 1) / p
					ok, count := waveCover(v, k, c)
					less, _ := waveCover(v, k, c-1)
					if !ok || less {
						t.Fatal(v, k, c, ok, less)
					}
					cases++
					moves += count
				}
			}
		}
	}
	t.Log("board/depth cases", cases, "candidate calls", moves)
	if cases == 0 {
		t.Fatal("no instances")
	}

	v := waveBoard{1440, 576, 1440 * 1440}
	if !v.optimal() || v.depth() != 617 {
		t.Fatal(v)
	}
	// With a 12 x 5 output the first seven rows and then the
	// remaining five need only 59 words each at depth five.
	w := waveBoard{12, 2, 60}
	if w.optimal() || w.depth() != 2 || (7+2)*5+7*2 > w.limit || (5+2)*5+12*2 > w.limit {
		t.Fatal(w)
	}
	variable := newRoom(12, 5, 5)
	if variable.next(12, false, 12) != 7 || variable.next(5, false, 12) != 5 {
		t.Fatal("counterexample")
	}

	valid := 0
	for n := 5; n <= 32765; n += 5 {
		q := waveBoard{n, 2 * (n / 5), n * n}
		if q.optimal() {
			valid++
		} else if n >= 70 {
			t.Fatalf("uncertified square %d", n)
		}
	}
	t.Log("certified square sizes", valid)
}

func TestWavesChunk(t *testing.T) {
	for _, cap := range []int{1, 2, 5, 16, 256, 511, 615, 617, 1440, 3072} {
		for k := 1; k <= 3072; k++ {
			for _, balanced := range []bool{true, false} {
				lo, hi, n := k, 0, 0
				for left := k; left > 0; {
					d := waveChunk(left, cap, balanced)
					if d < 1 || d > min(left, cap) {
						t.Fatal(k, cap, balanced, d)
					}
					lo, hi = min(lo, d), max(hi, d)
					left -= d
					n++
				}
				if n != (k+cap-1)/cap || balanced && hi-lo > 1 {
					t.Fatal(k, cap, balanced, n, lo, hi)
				}
			}
		}
	}
}
