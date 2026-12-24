package cyclic

import (
	"errors"
	"math/rand/v2"
	"slices"
	"testing"
)

func TestRunMemoryBudget(t *testing.T) {
	r := rand.New(rand.NewPCG(373, 9931231))
	var test RunPlan
	for rep := range 70 {
		k := []int{1, 12, 257, 512, 1155, 4096, 65537}[rep%7]
		x, y := make([]Pattern, 5), make([]Pattern, 7)
		for i := range x {
			x[i] = randomPattern(r, k, 2+2*i)
		}
		for j := range y {
			y[j] = randomPattern(r, k, 3+2*j)
		}
		x[0].Step = 0
		x[1].Step = 1
		y[0].Step = -1
		y[1].Step = 3
		p := patternPlan(t, k, x, y)
		want, got := make([]int64, 35), make([]int64, 36)
		for i := range x {
			p.simpleRow(want[i*7:(i+1)*7], i, byFloors)
		}
		got[35] = 83
		full := make([]RunEvent, p.WorkLen()+2)
		guard := RunEvent{456, 7, 121}
		for n := 0; n < len(full); n++ {
			work := full[:n:n]
			full[n] = guard
			if p.MulAuto(got[:35], work) != nil || !slices.Equal(got[:35], want) {
				t.Fatal(k, n, got, want)
			}
			rows := 0
			if err := p.VisitAuto(got, work, func(i int, row []int64) error {
				if cap(row) != 7 || i != rows || !slices.Equal(row, want[i*7:(i+1)*7]) {
					t.Fatal(k, i, n, row)
				}
				clear(row)
				rows++
				return nil
			}); err != nil || rows != 5 || got[35] != 83 || full[n] != guard {
				t.Fatal(k, n, rows, got[35], full[n], err)
			}
		}
		test = p
	}
	out := make([]int64, 35)
	work := make([]RunEvent, test.WorkLen())
	emit := func(int, []int64) error { return nil }
	if got := testing.AllocsPerRun(10, func() {
		if test.MulAuto(out, work) != nil || test.VisitAuto(out, nil, emit) != nil {
			t.Fatal("allocation test")
		}
	}); got != 0 {
		t.Fatal(got)
	}
	var blank RunPlan
	for _, err := range []error{blank.MulAuto(nil, nil), blank.VisitAuto(out, nil, emit), test.MulAuto(out[:34], nil),
		test.VisitAuto(out, nil, nil), test.VisitAuto(out[:6], work, emit)} {
		if err != ErrShape {
			t.Fatal(err)
		}
	}
	stop := errors.New("stop")
	calls := 0
	if err := test.VisitAuto(out, nil, func(i int, row []int64) error {
		calls++
		if i == 1 {
			return stop
		}
		return nil
	}); err != stop || calls != 2 {
		t.Fatal(err, calls)
	}
}

func TestChooseWithoutWork(t *testing.T) {
	rng := rand.New(rand.NewPCG(3764, 821659))
	for h := 0; h < 50000; h++ {
		d := uint32(2) + rng.Uint32N((1<<31)-2)
		a := uint32(1) + rng.Uint32N(d-1)
		m, step, depth := d, a, uint64(0)
		for {
			depth++
			if step > m/2 {
				step = m - step
			}
			if step <= 1 {
				break
			}
			m, step = step, m%step
		}
		p := rng.Uint64N(1<<62) + 1
		cost := rng.Uint64N(1<<62) + 1
		// Divide first to make an overflow-free reference including
		// shapes too large to allocate during tests.
		want := (2*cost-1)/(3*depth) < p
		if got := preferWalk(cost, p, d, a); got != want {
			t.Fatal(h, d, a, depth, p, cost, got, want)
		}
	}
	if !preferWalk(3, 1, 5, 2) || preferWalk(4, 1, 5, 2) {
		t.Fatal("tie")
	}
}
