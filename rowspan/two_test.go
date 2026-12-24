package rowspan

import (
	"math/rand/v2"
	"testing"
)

func TestTwoScanErrors(t *testing.T) {
	bad := []struct {
		width, step int
		objective   Objective
		slots       []int
	}{
		{0, 1, Loops, nil}, {MaxWidth + 1, 2, Bytes, nil}, {4, 3, Loops, nil}, {1, 1, 2, nil},
		{4, 1, Loops, []int{-1}}, {4, 1, Loops, []int{2, 2}}, {4, 1, Bytes, []int{3, 1}}, {4, 2, Bytes, []int{4}},
	}
	for _, tc := range bad {
		if _, err := SelectTwo(tc.width, tc.step, tc.slots, tc.objective); err != ErrInput {
			t.Fatalf("%+v accepted", tc)
		}
	}
	var s TwoScan
	for _, run := range [][2]int{{-1, 1}, {1, 1}, {1, 3}, {2, 9}, {7, 6}} {
		if s.Start(8, 2, Bytes) != nil || s.Add(1) != nil || s.AddRun(run[0], run[1]) != ErrInput || s.Add(7) != ErrInput {
			t.Fatalf("run %v did not poison scan", run)
		}
		if _, e := s.Finish(); e != ErrInput {
			t.Fatalf("finished invalid scan")
		}
	}
	if s.Start(1, 1, Bytes) != nil {
		t.Fatal("empty")
	}
	if p, e := s.Finish(); e != nil || p != (Double{}) {
		t.Fatalf("empty %v %v", p, e)
	}
	if _, e := s.Finish(); e != ErrInput {
		t.Fatal("second Finish")
	}
}

func TestTwoScanLongRuns(t *testing.T) {
	var s TwoScan
	for _, step := range []int{1, 2} {
		for _, obj := range []Objective{Loops, Bytes} {
			if s.Start(MaxWidth, step, obj) != nil || s.AddRun(0, 1<<24) != nil || s.AddRun(3<<24, MaxWidth) != nil {
				t.Fatal("range")
			}
			got, err := s.Finish()
			if want := (Double{0, 1 << 24, (3 << 24) - (2 - step), 1 << 24, 0, 16*(1<<22) + 4, 54*(1<<22) + 10}); err != nil || got != want {
				t.Fatalf("got %+v, %v want %+v", got, err, want)
			}
		}
	}
	allocs := testing.AllocsPerRun(100, func() {
		var scan TwoScan
		_ = scan.Start(MaxWidth, 2, Loops)
		_ = scan.AddRun(0, 1<<24)
		_ = scan.AddRun(3<<24, MaxWidth)
		_, _ = scan.Finish()
	})
	if allocs != 0 {
		t.Fatalf("%.1f allocations", allocs)
	}
}

func TestTwoScanRunEquivalence(t *testing.T) {
	r := rand.New(rand.NewPCG(758, 7991))
	var slots []int
	var s TwoScan
	for trial := 0; trial < 2000; trial++ {
		k := 1 + r.IntN(1024)
		step, obj := 1+r.IntN(2), Objective(r.IntN(2))
		_ = s.Start(k, step, obj)
		slots = slots[:0]
		for j := r.IntN(10); j < k; {
			end := min(k, j+1+r.IntN(91))
			if err := s.AddRun(j, end); err != nil {
				t.Fatal(err)
			}
			for j < end {
				slots = append(slots, j)
				j++
			}
			j += r.IntN(39)
		}
		got, err := s.Finish()
		want, e := SelectTwo(k, step, slots, obj)
		if err != nil || e != nil || got != want {
			t.Fatalf("trial %d at width %d got %+v want %+v", trial, k, got, want)
		}
	}
}
