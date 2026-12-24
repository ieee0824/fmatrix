package rowspan

import (
	"math/rand/v2"
	"testing"
)

func TestRunEnds(t *testing.T) {
	var s Scan
	rng := rand.New(rand.NewPCG(79238, 8947))
	for i := range 1200 {
		n := 17 + rng.IntN(111)
		var slots []int
		for j := 0; j < n; {
			j += rng.IntN(9)
			stop := min(j+1+rng.IntN(56), n)
			for ; j < stop; j++ {
				slots = append(slots, j)
			}
		}
		for _, alignment := range []int{1, 2} {
			for _, objective := range []Objective{Loops, Bytes} {
				want := brute(n, alignment, slots, objective)
				if got, err := Select(n, alignment, slots, objective); err != nil || got != want {
					t.Fatal(n, i, want, got, err)
				}
				for mode := range 3 {
					if s.Start(n, alignment, objective) != nil {
						t.Fatal("start")
					}
					for j := 0; j < len(slots); {
						end := j + 1
						for end < len(slots) && slots[end] == slots[end-1]+1 && (mode == 0 || rng.IntN(5*mode) != 0) {
							end++
						}
						if err := s.AddRun(slots[j], slots[end-1]+1); err != nil {
							t.Fatal(err)
						}
						j = end
					}
					got, err := s.Finish()
					if err != nil || got != want {
						t.Fatal(n, i, alignment, objective, mode, slots, want, got, err)
					}
				}
			}
		}
	}
}

func TestRunLarge(t *testing.T) {
	var s Scan
	n := MaxWidth &^ 7
	for _, step := range []int{1, 2} {
		for _, target := range []Objective{Loops, Bytes} {
			err := s.Start(n, step, target)
			if err != nil || s.AddRun(0, n) != nil {
				t.Fatal(err)
			}
			got, err := s.Finish()
			want := Choice{0, n, 0, 2 * n, 54 * (n / 8)}
			if got != want || err != nil {
				t.Fatal(got, want, err)
			}
			err = s.Start(n, step, target)
			if err != nil || s.AddRun(0, n-96) != nil || s.Add(n-1) != nil {
				t.Fatal(err)
			}
			got, err = s.Finish()
			want = Choice{0, n - 96, 1, 2*(n-96) + 8, 54*((n-96)/8) + 23}
			if got != want || err != nil {
				t.Fatal(got, want, err)
			}
		}
	}
	for _, bad := range [][2]int{{0, 0}, {1, 2}, {2, 2}, {3, 2}, {8, 18}, {-1, 1}} {
		_ = s.Start(17, 1, Loops)
		_ = s.AddRun(0, 2)
		if s.AddRun(bad[0], bad[1]) != ErrInput {
			t.Fatal(bad)
		}
		if _, err := s.Finish(); err != ErrInput {
			t.Fatal("must reset after error")
		}
	}
}
