package worddot

import (
	"slices"
	"testing"
)

func TestTwoPairs(t *testing.T) {
	const m = 6
	for _, w := range []int{1, 2, 4} {
		for _, k := range []int{1, 7, 8, 9, 128, 257, 513, 1031, 4101} {
			for _, n := range []int{1, 2, 3, 4, 5, 6, 7, 8, 11} {
				a, x := sample(w, m, k, n)
				clear(a[:k])
				for pos := range k {
					a[k+pos] = -1 << (w - 1)
					a[2*k+pos] = -1
					for j := range min(n, 4) {
						x[pos*n+j] = [...]int8{-128, 127, 127, -128}[j]
					}
				}
				want := dense(a, x, m, k, n)
				for _, g := range []int{1, 4, 8} {
					for _, capWords := range []int{257, 2048, 4096} {
						p, err := PackMasksLimit(a, m, k, w, g, true, capWords)
						if err != nil || p.WorkLen() > capWords {
							t.Fatal(w, k, n, g, capWords, err)
						}
						need := 2 * p.WorkLen()
						work := make([]uint32, need+1)
						for j := range work {
							work[j] = 0xfafafafa
						}
						dst := make([]int32, m*n+1)
						for j := range dst {
							dst[j] = 578
						}
						if err = p.MulTwoPairs(dst[:m*n:m*n], x, n, work[:need:need]); err != nil ||
							!slices.Equal(dst[:m*n], want) || dst[m*n] != 578 || work[need] != 0xfafafafa {
							t.Fatal(w, k, n, g, capWords, err)
						}
					}
				}
			}
		}
	}
}

func TestTwoPairsLayout(t *testing.T) {
	a, x := sample(2, 4, 31, 7)
	for _, n := range []int{0, 15, 4097} {
		if _, err := PackMasksLimit(a, 4, 31, 2, 4, true, n); err != ErrLayout {
			t.Fatal(n, err)
		}
	}
	p, err := PackMasksLimit(a, 4, 31, 2, 4, true, 16)
	if err != nil {
		t.Fatal(err)
	}
	dst, work := make([]int32, 4*7), make([]uint32, 2*p.WorkLen())
	if p.MulTwoPairs(dst[1:], x, 7, work) != ErrShape || p.MulTwoPairs(dst, x[1:], 7, work) != ErrShape || p.MulTwoPairs(dst, x, 7, work[1:]) != ErrLayout {
		t.Fatal("validation")
	}
	if testing.AllocsPerRun(10, func() {
		if p.MulTwoPairs(dst, x, 7, work) != nil {
			panic("two pairs")
		}
	}) != 0 {
		t.Fatal("heap")
	}
}
