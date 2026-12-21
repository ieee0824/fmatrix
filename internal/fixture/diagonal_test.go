package fixture

import (
	"math"
	"math/rand/v2"
	"testing"
)

func TestDiagonalFullRank(t *testing.T) {
	for _, s := range [][3]int{{1, 1, 1}, {7, 19, 17}, {129, 67, 261}, {512, 512, 512}} {
		m, k, n := s[0], s[1], s[2]
		a, b := Diagonal(m, k, n, rand.New(rand.NewPCG(2011, uint64(m*k+n))))
		check := func(x []float32, rows, cols, bound int) {
			if len(x) != rows*cols {
				t.Fatal(s, len(x))
			}
			for i := range rows {
				for j := range cols {
					v := x[i*cols+j]
					if v == 0 || float32(int(v)) != v || (i == j) != (int(v)&1 == 1) ||
						math.Abs(float64(v)) > float64(bound) {
						t.Fatal(s, i, j, v)
					}
				}
			}
		}
		check(a, m, k, 57)
		check(b, k, n, 15)
		// Remove the known diagonal to check the number of prototypes
		// independently of the dictionary encoder and the benchmark.
		for i := range min(m, k) {
			a[i*k+i]--
		}
		for start := 0; start < k; start += 64 {
			var ids []int
			for i := range m {
				match := false
				for _, other := range ids {
					same := true
					for j := start; j < min(k, start+64); j++ {
						if a[i*k+j]*a[other*k+start] != a[other*k+j]*a[i*k+start] {
							same = false
							break
						}
					}
					if same {
						match = true
						break
					}
				}
				if !match {
					ids = append(ids, i)
				}
			}
			if len(ids) > 8 {
				t.Fatal(s, start, len(ids))
			}
		}
	}
}
