package worddot

import (
	"slices"
	"testing"
)

func TestCachedPatterns(t *testing.T) {
	// Every possible key occurs, many keys in the same slot.
	a := make([]int8, 65536*4)
	for code := range 65536 {
		for t := range 4 {
			a[4*code+t] = signedNibble(uint16(code) >> (4 * t))
		}
		if pattern(quad(a[4*code:])) != uint32(code) {
			t.Fatal(code)
		}
	}
	for _, k := range []int{3, 4, 31, 257, 783, 784, 1024} {
		m := len(a) / k
		for _, cap := range []int{2048, 4096} {
			p, err := PackCached(a[:m*k], m, k, cap)
			if err != nil {
				t.Fatal(err)
			}
			q, err := PackMasksLimit(a[:m*k], m, k, 4, 4, true, cap)
			if err != nil || !slices.Equal(p.items, q.items) || !slices.Equal(p.cuts, q.cuts) || !slices.Equal(p.ends, q.ends) {
				t.Fatal(k, cap, err)
			}
		}
	}
	for i := range 7 {
		v := make([]int8, 7)
		v[i] = 16 // zero in its low four bits
		if _, err := PackCached(v, 1, 7, 4096); err != ErrValue {
			t.Fatal(i, err)
		}
	}
}
