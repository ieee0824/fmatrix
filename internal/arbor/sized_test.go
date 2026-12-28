package arbor

import (
	"math/rand/v2"
	"testing"
)

func TestDesignSized(t *testing.T) {
	rng := rand.New(rand.NewPCG(74, 165))
	for _, m := range []int{1, 32, 63, 64, 65, 130, 511} {
		for _, k := range []int{1, 2, 7, 32, 96, 128} {
			a := make([]int8, m*k)
			for i := range a {
				a[i] = int8(rng.IntN(2))
			}
			r, size, e := DesignSized(a, m, k)
			one, e2 := DesignOne(a, m, k, Center)
			if e != nil || e2 != nil || r != one || size < 0 || size > m*k/2-11*r.Count() {
				t.Fatal(m, k, e, e2, size)
			}
			got := 0
			for i := range m {
				var row [2 * MaxK]bool
				for j, v := range a[i*k : i*k+k] {
					row[j] = (v == 1) != r.Flipped(j)
				}
				for h := range r.Count() {
					x, y := r.Pair(h)
					if row[x] && row[y] {
						row[x], row[y], row[h+k] = false, false, true
					}
				}
				for _, v := range row {
					if v {
						got++
					}
				}
			}
			if got != size {
				t.Fatalf("m=%d k=%d count=%d want=%d", m, k, size, got)
			}
			a[0] = 2
			if _, _, err := DesignSized(a, m, k); err == nil {
				t.Fatal("nonbinary")
			}
		}
	}
}
