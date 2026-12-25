//go:build armprobe || chainbench

package blockdot

import (
	"slices"
	"testing"
)

func TestFactorLayout(t *testing.T) {
	for _, unique := range []bool{false, true} {
		k := 512
		a := crossedSupport(unique)
		for _, mode := range []int{Words8, RightPaired8} {
			q, err := PackFactors4(a, 64, k, mode)
			if err != nil {
				t.Fatal(err)
			}
			d, n, r := 16, 128, 128
			if unique {
				d, n, r = 64, 1024, 64
			}
			size := 4*d + 4*n + 2*r
			if mode == RightPaired8 {
				size -= n
			}
			if q.Classes() != d || q.Records() != n || q.References() != r || q.EndWords() != 0 ||
				q.Groups() != n/8 || q.Bytes() != size || q.WorkLen4() != naturalWords4(k)+4*d ||
				len(q.ids) != cap(q.ids) || len(q.parts.p.sparse) != cap(q.parts.p.sparse) {
				t.Fatal(mode, unique, d, n, r, size, q.Classes(), q.Records(), q.References(), q.Groups(), q.Bytes())
			}
		}
	}
}

func TestFactorRows(t *testing.T) {
	const m, k = 6, 4
	a := []int8{0, 0, 0, 0, 5, 3, 7, 1, 5, 0, 7, 0, 0, 3, 0, 1, 0, -1, 0, -1, 0, 0, 0, 0}
	q, err := PackFactors4(a, m, k, Words8)
	if err != nil {
		t.Fatal(err)
	}
	if q.Classes() != 3 || q.Records() != 3 || q.References() != 5 ||
		!slices.Equal(q.ends, []uint32{0, 2, 3, 4, 5, 5}) {
		t.Fatal(q)
	}
	out := make([]int32, 4*m)
	q.restore(out, []int32{1, 2, 3, 4, -2, -4, -6, -8, 6, 7, 8, 9})
	if !slices.Equal(out, []int32{0, 0, 0, 0, -1, -2, -3, -4, 1, 2, 3, 4, -2, -4, -6, -8, 6, 7, 8, 9, 0, 0, 0, 0}) {
		t.Fatal(out)
	}
	for _, size := range [][3]int{{0, k, Words8}, {m, k - 1, Words8}, {m, k, Walk8}, {m, k, Index12}} {
		if q, err := PackFactors4(a, size[0], size[1], size[2]); q != nil || err != ErrShape {
			t.Fatal(size, q, err)
		}
	}
	q, err = PackFactors4(make([]int8, 4), 1, 4, Words8)
	if err != nil || q.Bytes() != 0 || q.WorkLen4() != 0 || q.Records() != 0 || q.Classes() != 0 {
		t.Fatal(q, err)
	}
}
