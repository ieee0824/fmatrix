package cyclic

import (
	"errors"
	"math"
	"math/rand/v2"
	"slices"
	"testing"
)

func expanded(x Pattern, k int) []int64 {
	p := int64(x.Runs[len(x.Runs)-1].End)
	out := make([]int64, k)
	for i := range k {
		j := (int64(x.Step)*int64(i) + int64(x.Offset)) % p
		if j < 0 {
			j += p
		}
		for _, r := range x.Runs {
			if j < int64(r.End) {
				out[i] = int64(r.Value)
				break
			}
		}
	}
	return out
}

func patternPlan(t *testing.T, k int, x, y []Pattern) RunPlan {
	t.Helper()
	a, erra := NewRunLeft(k, x)
	b, errb := NewRunRight(k, y)
	p, err := PrepareRuns(a, b)
	if erra != nil || errb != nil || err != nil {
		t.Fatal(k, erra, errb, err)
	}
	return p
}

func randomPattern(rng *rand.Rand, p, runs int) Pattern {
	x := Pattern{Step: int32(rng.Uint32()), Offset: int32(rng.Uint32())}
	var from int
	for j := min(runs, p); j > 0; j-- {
		end := p
		if j > 1 {
			end = from + 1 + rng.IntN(p-from-j+1)
		}
		x.Runs = append(x.Runs, Run{int32(end), rng.Int32N(23) - 11})
		from = end
	}
	return x
}

func checkRuns(t *testing.T, k int, x, y []Pattern) {
	t.Helper()
	plan := patternPlan(t, k, x, y)
	m, _, n := plan.Dims()
	want := make([]int64, m*n)
	columns := make([][]int64, n)
	for j, v := range y {
		columns[j] = expanded(v, k)
	}
	for i, v := range x {
		row := expanded(v, k)
		for j, col := range columns {
			for h, a := range row {
				want[i*n+j] += a * col[h]
			}
		}
	}
	out := make([]int64, len(want)+1)
	out[len(want)] = 917
	if err := plan.Mul(out[:len(want)]); err != nil || !slices.Equal(out[:len(want)], want) || out[len(want)] != 917 {
		t.Fatal(k, x, y, err, out, want)
	}
	rows := 0
	err := plan.Visit(out, func(i int, row []int64) error {
		if rows != i || cap(row) != n || !slices.Equal(row, want[i*n:(i+1)*n]) {
			t.Fatal(k, i, row)
		}
		rows++
		clear(row)
		return nil
	})
	if err != nil || rows != m || out[len(want)] != 917 {
		t.Fatal(rows, err)
	}
	if err := plan.MulWalk(out[:len(want)]); err != nil || !slices.Equal(out[:len(want)], want) || out[len(want)] != 917 {
		t.Fatal("walk", k, x, y, out, want, err)
	}
	clear(out[:len(want)])
	work := make([]RunEvent, plan.WorkLen()+1)
	guard := RunEvent{333, 555, 777}
	for i := range work {
		work[i] = guard
	}
	if err := plan.MulSweep(out[:len(want)], work[:len(work)-1]); err != nil || !slices.Equal(out[:len(want)], want) {
		t.Fatalf("sweep k=%d x=%v y=%v got=%v want=%v err=%v", k, x, y, out[:len(want)], want, err)
	}
	rows = 0
	err = plan.VisitSweep(out, work, func(i int, row []int64) error {
		if rows != i || cap(row) != n || !slices.Equal(row, want[i*n:(i+1)*n]) {
			t.Fatal(k, i, row)
		}
		rows++
		clear(row)
		return nil
	})
	if err != nil || rows != m || out[len(want)] != 917 || work[len(work)-1] != guard {
		t.Fatal(rows, err, work[len(work)-1])
	}
}

func TestRunProducts(t *testing.T) {
	rng := rand.New(rand.NewPCG(5981, 642198))
	total := 0
	for i := range 600 {
		k := []int{1, 6, 16, 72, 105, 121, 251, 510, 1024, 1 + rng.IntN(2048)}[i%10]
		var div []int
		for p := 1; p <= k; p++ {
			if k%p == 0 {
				div = append(div, p)
			}
		}
		patterns := func(n int) []Pattern {
			v := make([]Pattern, n)
			for j := range v {
				p := k
				if j&1 == 1 {
					p = div[rng.IntN(len(div))]
				}
				v[j] = randomPattern(rng, p, 1+rng.IntN(24))
				if j%5 == 0 {
					v[j].Step = []int32{0, 1, -1, 2, math.MinInt32}[rng.IntN(5)]
				}
			}
			return v
		}
		x, y := patterns(1+rng.IntN(8)), patterns(2+rng.IntN(7))
		checkRuns(t, k, x, y)
		total += len(x) * len(y)
	}
	// The product of the two jump heights exceeds signed 64-bit range.
	checkRuns(t, 2, []Pattern{{-1, 0, []Run{{1, math.MinInt32}, {2, math.MaxInt32}}}},
		[]Pattern{{1, 0, []Run{{1, -math.MaxInt32}, {2, math.MaxInt32}}}})
	t.Log(total + 1)
}

func TestRunBuffers(t *testing.T) {
	x := []Pattern{{3, 1, []Run{{2, 1}, {5, -3}, {7, 5}}}, {-4, 2, []Run{{1, -5}, {7, 6}}}}
	p := patternPlan(t, 7, x, x)
	var blank RunPlan
	out := make([]int64, 5)
	emit := func(int, []int64) error { return nil }
	for _, err := range []error{blank.Mul(nil), blank.Visit(out, emit), p.Visit(out, nil), p.Visit(out[:1], emit), p.Mul(out[:3]), p.Mul(out)} {
		if err != ErrShape {
			t.Fatal(err)
		}
	}
	stop := errors.New("stop")
	if blank.MulWalk(nil) != ErrShape || p.MulWalk(out[:3]) != ErrShape || p.MulWalk(out) != ErrShape {
		t.Fatal("walk shape")
	}
	if p.WorkLen() != 10 || blank.WorkLen() != 0 {
		t.Fatal(p.WorkLen())
	}
	work := make([]RunEvent, p.WorkLen())
	for _, err := range []error{blank.MulSweep(nil, nil), blank.VisitSweep(out, nil, emit), p.VisitSweep(out, work, nil), p.VisitSweep(out[:1], work, emit), p.MulSweep(out[:3], work), p.MulSweep(out, work), p.MulSweep(out[:4], work[:9]), p.VisitSweep(out, work[:9], emit)} {
		if err != ErrShape {
			t.Fatal(err)
		}
	}
	rows := 0
	if err := p.Visit(out, func(int, []int64) error { rows++; return stop }); err != stop || rows != 1 {
		t.Fatal(rows, err)
	}
	rows = 0
	if err := p.VisitSweep(out, work, func(int, []int64) error { rows++; return stop }); err != stop || rows != 1 {
		t.Fatal(rows, err)
	}
	alloc := testing.AllocsPerRun(100, func() {
		if p.Mul(out[:4]) != nil || p.Visit(out, emit) != nil || p.MulSweep(out[:4], work) != nil || p.VisitSweep(out, work, emit) != nil || p.MulWalk(out[:4]) != nil {
			t.Fatal("multiply")
		}
	})
	if alloc != 0 {
		t.Fatal(alloc)
	}
}
