package flowcases

import (
	"math"
	"slices"
	"testing"
)

func TestCenter(t *testing.T) {
	// Enumerate both the zero candidate and every actual input, with
	// column supports of different sizes. Check the tie-breaking too.
	for k := 1; k <= 4; k++ {
		cols := make([]column, k)
		for j := range cols {
			cols[j].rows = make([]uint32, []int{4, 0, 3, 7}[j])
		}
		for count := 0; count <= 9; count++ {
			total := column{rows: make([]uint32, count)}
			for bits := 0; bits < 1<<(2*k); bits++ {
				var b [4]int64
				for j := range cols {
					b[j] = []int64{0, 17, -1, math.MinInt64}[(bits>>(2*j))&3]
				}
				cost := func(v int64) int {
					visits := 0
					if v != 0 {
						visits = count
					}
					for i, c := range cols {
						if b[i] != v {
							visits += len(c.rows)
						}
					}
					return visits
				}
				var want int64
				for _, v := range b[:k] {
					if cost(v) < cost(want) {
						want = v
					}
				}
				if got := center(cols, &total, &b); got != want {
					t.Fatalf("sum %d, x %v: got %d, want %d", count, b[:k], got, want)
				}
			}
		}
	}
}

func TestBuffers(t *testing.T) {
	if _, err := Compile("unknown", []int64{1}, 1, 1); err != ErrMethod {
		t.Fatal("accepted unknown method")
	}
	for _, name := range methods {
		if _, err := Compile(name, nil, math.MaxInt, 2); err != ErrShape {
			t.Fatal(name, "accepted bad dimensions")
		}
		if _, err := Compile(name, []int64{1}, 1, 0); err != ErrShape {
			t.Fatal(name, "accepted zero width")
		}
		a := []int64{math.MaxInt64, 1, 2, math.MinInt64, 0, -1}
		p, err := Compile(name, a, 2, 3)
		if err != nil {
			t.Fatal(name, err)
		}
		if p.WorkLen(0) != -1 || p.WorkLen(math.MaxInt) != -1 {
			t.Fatal(name, "bad work request")
		}
		x := []int64{math.MinInt64, 4, 4}
		expected := direct(a, x, 2, 3, 1)
		clear(a) // Plans must own all their arrays.
		dst := []int64{25, -7}
		w := make([]int64, p.WorkLen(1))
		if p.Mul(dst, x[:2], 1, w) != ErrShape || p.Mul(dst, x, 0, w) != ErrShape ||
			p.Mul(dst, x, math.MaxInt, w) != ErrShape || p.Mul(x[1:], x, 1, w) != ErrShape {
			t.Fatal(name, "invalid input length or overlap")
		}
		if len(w) > 0 {
			if p.Mul(dst, x, 1, w[1:]) != ErrWork || p.Mul(w[:2], x, 1, w) != ErrShape {
				t.Fatal(name, "invalid work")
			}
		}
		if !slices.Equal(dst, []int64{25, -7}) || !slices.Equal(x, []int64{math.MinInt64, 4, 4}) {
			t.Fatal(name, "failed call wrote to a buffer")
		}
		if a := testing.AllocsPerRun(20, func() {
			if err := p.Mul(dst, x, 1, w); err != nil {
				panic(err)
			}
		}); a != 0 {
			t.Fatal(name, "allocations per call", a)
		}
		if !slices.Equal(dst, expected) {
			t.Fatal(name, "input matrix alias")
		}
	}
}
