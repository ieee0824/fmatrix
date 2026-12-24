package rowspan

import (
	"math/rand/v2"
	"testing"
)

func TestSeparated(t *testing.T) {
	r := rand.New(rand.NewPCG(82633, 775))
	for trial := range 20000 {
		var arr [18]Run
		runs := arr[:0]
		add := func(pos, length int) int {
			runs = append(runs, Run{pos, pos + length})
			return pos + length
		}
		p := r.IntN(15)
		if trial%3 == 0 {
			p = add(p, 1) + 7 + r.IntN(10)
		}
		if trial%7 != 0 {
			p = add(p, 1+r.IntN(117)) + 7 + r.IntN(15)
		}
		for range r.IntN(14) {
			p = add(p, 1) + 1 + r.IntN(6)
		}
		p += 6
		if trial%5 != 0 {
			p = add(p, 1+r.IntN(124))
		}
		if trial%3 == 1 {
			p = add(p+7+r.IntN(10), 1)
		}
		width := p + r.IntN(12)
		for _, step := range []int{1, 2} {
			for _, obj := range []Objective{Loops, Bytes} {
				got, ok := Separated(width, step, runs, obj)
				var s TwoScan
				_ = s.Start(width, step, obj)
				for _, run := range runs {
					_ = s.AddRun(run.Start, run.End)
				}
				want, err := s.Finish()
				if !ok || err != nil || got != want {
					t.Fatalf("trial=%d width=%d step=%d obj=%d runs=%v ok=%t got=%v want=%v", trial, width, step, obj, runs, ok, got, want)
				}
			}
		}
	}
}

func TestSeparatedReject(t *testing.T) {
	for _, runs := range [][]Run{
		{{-1, 1}}, {{1, 1}}, {{77, 81}}, {{0, 6}, {6, 9}}, {{0, 5}, {4, 7}},
		{{1, 8}, {14, 16}}, {{1, 2}, {5, 15}}, {{0, 8}, {32, 40}, {56, 64}},
	} {
		if _, ok := Separated(80, 2, runs, Loops); ok {
			t.Fatalf("accepted %v", runs)
		}
	}
	for _, args := range [][3]int{{0, 2, 0}, {MaxWidth + 1, 2, 0}, {1, 0, 0}, {1, 3, 0}, {1, 2, 2}} {
		if _, ok := Separated(args[0], args[1], nil, Objective(args[2])); ok {
			t.Fatalf("accepted %v", args)
		}
	}
}
