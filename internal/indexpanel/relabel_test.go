//go:build !armprobe

package indexpanel

import (
	"slices"
	"testing"
)

func TestRelabel(t *testing.T) {
	// The inverse of the permutation must apply to the exception stream
	// too. Map the first 16 columns of a shorter matrix to the worst row.
	const m, k, d = 67, 17, 16
	labels := append(slices.Clone(trapped), 0)
	cols := make([]byte, 0, m*d)
	a := make([]int8, m*k)
	for i := range m {
		for j := range k {
			if (i%2 == 0 && j != 16) || (i%2 != 0 && j != 5) {
				cols = append(cols, byte(j))
				a[i*k+j] = 1
			}
		}
	}
	b := make([]int8, k*4)
	for i := range b {
		b[i] = int8(103*i - 21)
	}
	for layout := MatchRows; layout <= MatchSingle; layout++ {
		tmp, keys := slices.Clone(cols), slices.Clone(labels)
		p, err := PackRelabeled(tmp, m, k, d, layout, keys)
		if err != nil || p.Spills() < 5*((m+1)/2) || !slices.Equal(cols, tmp) || !slices.Equal(labels, keys) {
			t.Fatal(layout, err)
		}
		clear(tmp)
		clear(keys)
		check(t, p, b, reference(a, b, m, k))
	}
	for _, bad := range [][]byte{nil, {0, 0}, {0, 128}, {1, 255}} {
		if _, err := PackRelabeled([]byte{0}, 1, 2, 1, MatchRows, bad); err != ErrShape {
			t.Fatal(bad)
		}
	}
	if _, err := PackRelabeled([]byte{2}, 1, 2, 1, MatchRows, []byte{1, 0}); err != ErrShape {
		t.Fatal("column outside input")
	}
}
