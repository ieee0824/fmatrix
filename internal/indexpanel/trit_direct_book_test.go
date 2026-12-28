//go:build !armprobe

package indexpanel

import (
	"bytes"
	"testing"
)

func TestDirectBook(t *testing.T) {
	for _, m := range []int{1, 15, 16, 17, 1021, 4096} {
		for _, dual := range []bool{true, false} {
			a := make([]int8, 128*m)
			size := m
			if !dual {
				size += m
			}
			for i := range a {
				// Include a zero row and full rows at signed extremes.
				switch (i >> 7) % 4 {
				case 0:
					a[i] = 0
				case 1:
					a[i] = -1
				case 2:
					a[i] = 1
				default:
					a[i] = int8(i%3) - 1
				}
				if a[i] != 0 {
					size += 2
				}
			}
			ref, e := PackTritBook(a, m, 128, BookBasis, dual, 128, size, nil, nil)
			if e != nil {
				t.Fatal(e)
			}
			got, e := PackTritDirect(a, m, dual, size)
			if e != nil || !bytes.Equal(got.data, ref.data) || got.WorkLen4() != ref.WorkLen4() {
				t.Fatal(m, dual, e)
			}
			for _, n := range []int{-1, size - 2, size - 1, size + 1, size + 2, 258*m + 1} {
				if _, e = PackTritDirect(a, m, dual, n); e != ErrShape {
					t.Fatal(m, dual, size, n)
				}
			}
			a[len(a)-1] = 2
			if _, e = PackTritDirect(a, m, dual, size); e != ErrShape {
				t.Fatal("invalid trit")
			}
		}
	}
	if _, e := PackTritDirect(nil, 4097, true, 1); e != ErrShape {
		t.Fatal("bounds")
	}
}
