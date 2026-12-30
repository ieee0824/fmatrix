package orbit

import (
	"slices"
	"testing"
)

func TestGivenTree(t *testing.T) {
	for _, p := range [][]int{nil, {-1}, {2, -1, 3}, {-2, 1, 2}, {0, -1, -1}, {2, -1, 0}, {2, 0, 1}} {
		if _, err := CompileTree(make([]int64, 9), 3, 3, nil, 0, p, false); err != ErrShape {
			t.Fatal(p, err)
		}
	}
	a := []int64{1, -1, 2, 4, -4, 6, 1, -1, 2}
	label := []int{1, 0, 1}
	parent := []int{2, 0, -1}
	p, e := CompileTree(a, 3, 3, label, 2, parent, false)
	if e != nil {
		t.Fatal(e)
	}
	stat := p.Stats()
	if stat.Price != stat.SearchWeight || stat.RootEdges != 1 || stat.Negative == 0 || stat.Candidates != 3 {
		t.Fatal(stat)
	}
	x := []int64{5, -4, 7}
	want := []int64{23, 78, 23}
	clear(a)
	clear(label)
	clear(parent)
	y := make([]int64, 3)
	if p.Mul(y, x, 1, make([]int64, p.WorkLen(1))) != nil || !slices.Equal(y, want) {
		t.Fatal(y)
	}
}
