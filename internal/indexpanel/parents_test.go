//go:build !armprobe || (cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && corpus128probe && widekeysprobe && pairtrapprobe && frontierprobe && parentsprobe)

package indexpanel

import (
	"fmatrix/internal/coindex"
	"slices"
	"testing"
)

func TestParentsSameEncoding(t *testing.T) {
	for _, c := range [][2]int{{1, 1}, {65, 4}, {256, 5}, {257, 6}, {513, 8}, {522, 9}, {2057, 16}} {
		m, n := c[0], c[1]
		k := 8 * n
		a := make([]int8, m*k)
		for j := 0; j < n; j++ {
			if j%4 == 0 {
				continue
			}
			for i := range m {
				v := byte((i%17 + 7*(i/17) + j*(i/289)) % max(j, 3))
				for b := range 8 {
					a[i*k+8*j+b] = int8(v >> b & 1)
				}
			}
		}
		orig := slices.Clone(a)
		ref, err := PackWide(a, m, k, 16, coindex.Operations)
		if err != nil {
			t.Fatal(err)
		}
		for mode := coindex.WarmPlain; mode <= coindex.WarmMean64; mode++ {
			p, err := PackWarm(a, m, k, mode)
			if err != nil || !slices.Equal(p.data, ref.data) || !slices.Equal(a, orig) {
				t.Fatal("warm encoding", m, n, mode, err)
			}
			verifyWide(t, p, a, 16)
		}
		for mode := coindex.ParentPlain; mode <= coindex.ParentTwo; mode++ {
			p, err := PackParents(a, m, k, mode)
			if err != nil || !slices.Equal(p.data, ref.data) || !slices.Equal(a, orig) {
				t.Fatal("encoding", m, n, mode, err)
			}
			verifyWide(t, p, a, 16)
		}
	}
	for _, a := range [][]int8{nil, {0, 0, 0, 0, 0, 0, 0}, {0, 0, 0, 0, 0, 0, -1, 0}, make([]int8, 136)} {
		if _, e := PackWarm(a, 1, len(a), coindex.WarmMean32); e != ErrShape {
			t.Fatal(a)
		}
		if _, e := PackParents(a, 1, len(a), coindex.ParentTwo); e != ErrShape {
			t.Fatal(a)
		}
	}
}
