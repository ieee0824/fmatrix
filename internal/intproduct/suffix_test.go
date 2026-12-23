package intproduct

import (
	"fmatrix/corner"
	"math"
	"math/rand/v2"
	"slices"
	"testing"
)

func TestFixedSuffixes(t *testing.T) {
	r := rand.New(rand.NewPCG(98, 232))
	for m := 1; m < 13; m++ {
		for k := 1; k < 32; k++ {
			a := make([]int32, m*k)
			for i := range a {
				a[i] = int32(r.Uint32())
			}
			a[0] = math.MinInt32
			table := Suffixes(a, k)
			for n := 1; n < 16; n += 2 {
				v := make([]int32, k*n)
				for i := range v {
					v[i] = int32(r.IntN(85) - 42)
				}
				b, err := corner.Pack(v, k, n)
				if err != nil {
					t.Fatal(err)
				}
				out, want := make([]int64, m*n), make([]int64, m*n)
				for j := range out {
					out[j] = -34
				}
				Triple(want, a, v, m, k, n)
				FromSuffixes(out, table, b.Entries(nil), k, n)
				if !slices.Equal(out, want) {
					t.Fatal(m, k, n)
				}
			}
		}
	}
}
