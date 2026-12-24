package proximity

import (
	"math"
	"reflect"
	"testing"
)

func TestStaircaseAndRepeatedTies(t *testing.T) {
	for _, reverse := range []bool{false, true} {
		const n = 173
		const reps = 5
		p := Policy{Span: 100000, Radius: n, Group: 7}
		cols := []int{}
		ends := []int{}
		for j := range reps {
			cur := 0
			cols = append(cols, cur)
			for i := 1; i <= n; i++ {
				d := i
				if reverse {
					d = n - i + 1
				}
				for z := 0; z < 1+(i+j)%3; z++ {
					cur += d
					cols = append(cols, cur)
				}
			}
			ends = append(ends, len(cols))
		}
		want, e := Sparse(cols, ends, p.Span, p)
		got, err := CompactSparse(cols, ends, p.Span, p)
		if err != nil || e != nil || !reflect.DeepEqual(got, want) {
			t.Fatal(reverse, err, e)
		}
	}
}

func TestCompactBounds(t *testing.T) {
	for _, k := range []int{8192, 1048576, math.MaxInt32} {
		s, err := makeCompact(1, k, k, Policy{k, 16, 8})
		if err != nil || len(s.stack) != 16 || len(s.events) != 32 || len(s.heads) != 17 {
			t.Fatal(k, err)
		}
		got, err := CompactSparse([]int{0, k - 3, k - 1}, []int{0, 3}, k, Policy{k, 16, 8})
		if err != nil || got.ByRadius[1].Records != 3 || got.ByRadius[2].Records != 2 {
			t.Fatal(k, got, err)
		}
	}
	if _, err := CompactDense([]int8{1, 0}, 1, 1, Policy{1, 0, 1}); err != ErrShape {
		t.Fatal("shape")
	}
	for _, x := range [][]int{{-1}, {1, 1}, {9}, {2, 0}} {
		if _, err := CompactSparse(x, []int{len(x)}, 9, Policy{3, 9, 1}); err != ErrShape {
			t.Fatal(x)
		}
	}
	if _, err := CompactSparse([]int{0}, []int{3, 1}, 3, Policy{2, 4, 0}); err != ErrShape {
		t.Fatal("invalid")
	}
}

func TestCompactBudget(t *testing.T) {
	// The number of pending events can approach twice the radius:
	// the second segment cannot flush a partial predecessor.
	const r = 16
	var columns, ends []int
	for i := range 5 {
		for j := 1; j <= r-i%2; j++ {
			columns = append(columns, j*64, j*64+j)
		}
		ends = append(ends, len(columns))
	}
	p := Policy{2048, r, 8}
	x, err := CompactSparse(columns, ends, 2048, p)
	y, _ := Sparse(columns, ends, 2048, p)
	if err != nil || !reflect.DeepEqual(x, y) {
		t.Fatal(err, x, y)
	}
}
