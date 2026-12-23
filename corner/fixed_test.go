package corner

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"
)

func TestFixedControlReuse(t *testing.T) {
	rng := rand.New(rand.NewPCG(7349, 2889))
	const m, k = 23, 61
	for run := range 115 {
		var e []Entry
		for i := range m {
			for j := range k {
				if run == 1 && j == i || run > 1 && rng.IntN(run) == 0 {
					e = append(e, Entry{int32(i), int32(j), int64(1 - 2*(i%2))})
				}
			}
		}
		a, x := operand(t, m, k, e)
		l, err := PreparePositionLeft(a)
		r, err2 := PrepareOverlapLeft(a)
		if err != nil || err2 != nil || l.Bytes() < a.Bytes() || (r.Bytes() == 0) != (a.Count() == 0) {
			t.Fatal(err, err2)
		}
		var check []func()
		for n := 1; n <= 9; n++ {
			var f []Entry
			for j := range n {
				for i := range k {
					if n == 1 && i == 0 || n >= 3 && rng.IntN(n) == 0 {
						f = append(f, Entry{int32(i), int32(j), int64(1 - 2*(j%2))})
					}
				}
			}
			b, y := operand(t, k, n, f)
			want := direct(x, y, m, k, n)
			p, err := l.With(b)
			q, err2 := r.With(b)
			if err != nil || err2 != nil {
				t.Fatal(err, err2)
			}
			// Verify all of them after constructing later plans. Singleton
			// split positions must not have changed on previously shared rows.
			check = append(check, func() {
				dst := make([]int64, len(want))
				if p.Mul(dst, make([]int64, p.WorkLen())) != nil || !slices.Equal(dst, want) {
					t.Fatal("position", run, n)
				}
				clear(dst)
				if q.Mul(dst) != nil || !slices.Equal(dst, want) {
					t.Fatal("overlap", run, n)
				}
			})
		}
		for _, f := range check {
			f()
		}
	}
}

func TestFixedErrors(t *testing.T) {
	if _, err := PreparePositionLeft(nil); err != ErrShape {
		t.Fatal(err)
	}
	if _, err := PrepareOverlapLeft(nil); err != ErrShape {
		t.Fatal(err)
	}
	a, _ := New(1, 2, []Entry{{0, 0, math.MaxInt64}})
	b, _ := New(2, 1, []Entry{{0, 0, 1}})
	l, _ := PreparePositionLeft(a)
	r, _ := PrepareOverlapLeft(a)
	for input, want := range map[*Matrix]error{nil: ErrShape, a: ErrShape, b: ErrRange} {
		if _, err := l.With(input); err != want {
			t.Fatal(err)
		}
		if _, err := r.With(input); err != want {
			t.Fatal(err)
		}
	}
}
