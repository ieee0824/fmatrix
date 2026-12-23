package corner

import (
	"errors"
	"math"
	"slices"
	"testing"
)

func verifyStars(t *testing.T, a, b *Matrix, m, k, n int, want []int64) uint64 {
	t.Helper()
	p, err := PrepareStars(a, b)
	if err != nil {
		t.Fatal(err)
	}
	if r, l, c := p.Dims(); r != m || l != k || c != n {
		t.Fatal("star shape")
	}
	empty := a.Count() == 0 || b.Count() == 0
	size := p.WorkLen()
	if empty != (p.Bytes() == 0) || empty != (p.WorkBytes() == 0) || !empty && size != n {
		t.Fatal("star sizes")
	}
	storage := make([]int64, m*n+2)
	for i := range storage {
		storage[i] = 47
	}
	work := make([]StarSlot, size+2)
	dirty := StarSlot{sum: 77, opened: -47, chosen: -1, first: -2, next: -3, last: -4}
	for i := range work {
		work[i] = dirty
	}
	got := storage[1 : 1+m*n]
	rank, err := p.MulWithRank(got, work[1:1+size])
	if err != nil || !slices.Equal(got, want) || storage[0] != 47 || storage[m*n+1] != 47 || work[0] != dirty || work[size+1] != dirty {
		for i, v := range got {
			if v != want[i] {
				t.Fatalf("stars (%d,%d) got %d want %d at %dx%dx%d", i/n, i%n, v, want[i], m, k, n)
			}
		}
		t.Fatal("star bounds", err)
	}
	seen := 0
	if err := p.Visit(got[:n], work[1:1+size], func(i int, row []int64) error {
		if i != seen || cap(row) != n || !slices.Equal(row, want[i*n:i*n+n]) {
			t.Fatal("stream", i)
		}
		seen++
		return nil
	}); err != nil || seen != m {
		t.Fatal(err, seen)
	}
	control, err := PrepareOverlaps(a, b)
	if err != nil || control.Mul(got) != nil || !slices.Equal(got, want) ||
		(control.Bytes() == 0) != empty || control.Mul(nil) != ErrShape {
		t.Fatal("interval join", err)
	}
	if mr, kr, nr := control.Dims(); mr != m || kr != k || nr != n {
		t.Fatal("interval join shape")
	}
	if p.Mul(nil, work) != ErrShape || size > 0 && p.Mul(got, work[:size-1]) != ErrShape {
		t.Fatal("missing validation")
	}
	return rank
}

func TestStarRankExhaustive(t *testing.T) {
	// Use every ternary signal as a row of X and a column of Y.
	// The matrix product is computed on the integrated operands A,B.
	var all uint64
	for k, q := 1, 3; k <= maxRankTest; k, q = k+1, q*3 {
		a, b := make([]int32, q*k), make([]int32, q*k)
		x := make([]int32, q*k)
		for i := range q {
			for j, v := 0, i; j < k; j, v = j+1, v/3 {
				y := int32(v%3 - 1)
				x[i*k+j] = y
				if i > 0 {
					y += a[(i-1)*k+j]
				}
				a[i*k+j], b[j*q+i] = y, y
			}
		}
		left, _ := Pack(a, q, k)
		right, _ := Pack(b, k, q)
		rank := verifyStars(t, left, right, q, k, q, direct(a, b, q, k, q))
		var want uint64
		var total Incidence
		for i := range q {
			for j := range q {
				h, r, c, _ := overlapMatrix(x[i*k:i*k+k], x[j*k:j*k+k])
				want += uint64(smallRank(h, r, c))
				cur := enumerateIncidence(x[i*k:i*k+k], x[j*k:j*k+k])
				total.Left += cur.Left
				total.Right += cur.Right
				total.Overlaps += cur.Overlaps
			}
		}
		if stats, err := CountIncidence(left, right); err != nil || stats != total {
			t.Fatal("incidence", k, stats, total, err)
		}
		if rank != want {
			t.Fatal("rank sum", k, rank, want)
		}
		all += rank
	}
	if all != 1108688 {
		t.Fatal("rank total", all)
	}
}

func TestStarEdges(t *testing.T) {
	x := []int32{math.MinInt32, math.MaxInt32}
	a, _ := Pack(x, 2, 1)
	b, _ := Pack(x, 1, 2)
	verifyStars(t, a, b, 2, 1, 2, direct(x, x, 2, 1, 2))
	if _, err := PrepareStars(b, a); err != ErrRange {
		t.Fatal(err)
	}
	if _, err := PrepareStars(nil, b); err != ErrShape {
		t.Fatal(err)
	}
	if _, err := PrepareOverlaps(b, a); err != ErrRange {
		t.Fatal(err)
	}
	if _, err := PrepareOverlaps(a, nil); err != ErrShape {
		t.Fatal(err)
	}
	p, _ := PrepareStars(a, b)
	var out [4]int64
	work := make([]StarSlot, p.WorkLen())
	if testing.AllocsPerRun(10, func() {
		if p.Mul(out[:], work) != nil {
			panic("Mul")
		}
	}) != 0 {
		t.Fatal("heap")
	}
	stop := errors.New("stop")
	fn := func(int, []int64) error { return stop }
	if p.Visit(out[:], work, fn) != stop || p.Visit(nil, work, fn) != ErrShape || p.Visit(out[:], work, nil) != ErrShape || p.Visit(out[:], nil, fn) != ErrShape {
		t.Fatal("Visit checks")
	}
}

func TestStarSingleCellRanks(t *testing.T) {
	for k, q := 1, 3; k <= 4; k, q = k+1, q*3 {
		all := make([]int32, k*q)
		for i := range q {
			for j, v := 0, i; j < k; j, v = j+1, v/3 {
				all[i*k+j] = int32(v%3) - 1
			}
		}
		for i := range q {
			x := all[i*k : i*k+k]
			a, _ := Pack(x, 1, k)
			for j := range q {
				y := all[j*k : j*k+k]
				b, _ := Pack(y, k, 1)
				h, r, c, _ := overlapMatrix(x, y)
				want := smallRank(h, r, c)
				if got := verifyStars(t, a, b, 1, k, 1, direct(x, y, 1, k, 1)); got != uint64(want) {
					t.Fatal(x, y, got, want)
				}
			}
		}
	}
}
