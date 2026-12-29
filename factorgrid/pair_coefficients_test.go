package factorgrid

import (
	"math"
	"math/rand/v2"
	"testing"
)

func TestCoupledHalves(t *testing.T) {
	rng := rand.New(rand.NewPCG(246, 58))
	fails := 0
	for range 10000 {
		d, e := int64(rng.Uint64()), int64(rng.Uint64())
		u, v, ok := halves(d, e)
		if ok != ((d^e)&1 == 0) || ok && (u+v != d || v-u != e) {
			t.Fatal(d, e)
		}
		if ok && ((d-e)>>1)+((d+e)>>1) != d {
			fails++
		}
	}
	if fails == 0 {
		t.Fatal("missed overflow")
	}
	u, v, ok := halves(math.MinInt64, math.MinInt64)
	if !ok || u != math.MinInt64 || v != 0 {
		t.Fatal(u, v, ok)
	}
	t.Log("wrong independently rounded pairs", fails)
}

func TestPairCoefficients(t *testing.T) {
	rng := rand.New(rand.NewPCG(246, 90))
	count := 0
	for r := 1; r <= 10; r++ {
		q := r - 1
		w := make([]int64, r+1)
		for mask := range 1 << (r + 1) {
			valid := true
			for i := range w {
				w[i] = int64(rng.Uint64())&^1 | int64(mask>>i&1)
			}
			for i := 1; i < r; i++ {
				valid = valid && ((w[i]^w[r-i])&1 == 0)
			}
			raw, _, _ := pairCoefficients(w, ComplementPairs)
			pruned, _, _ := pairCoefficients(w, PrunedPairs)
			split, repair, err := pairCoefficients(w, SplitPairs)
			if (err == nil) != valid || err != nil && err != ErrLayerMethod {
				t.Fatal(r, mask, err)
			}
			if valid && repair != ((w[0]^w[r])&1 != 0) {
				t.Fatal("top", r, mask)
			}
			if q > 0 && (pruned[2*q-1] != 0 || valid && split[2*q-1] != 0) {
				t.Fatal("middle", r, mask)
			}
			for j := 0; j <= q; j++ {
				i := 2 * j
				d, e := -raw[i], raw[i+1]
				if pruned[i] != d || pruned[i+1] != d+e {
					t.Fatal("basis", r, j)
				}
				if !valid {
					continue
				}
				u, v := split[i], split[i+1]
				if repair && j == q {
					if u != e-d || v != d {
						t.Fatal("repair", r, j)
					}
				} else if u+v != d || v-u != e {
					t.Fatal("half", r, j)
				}
			}
			for i := 0; i <= q; i++ {
				a, b, c := int64(0), int64(0), int64(1)
				for j := 0; j <= i; j++ {
					a -= c * raw[2*j]
					b += c * raw[2*j+1]
					c = c * int64(i-j) / int64(j+1)
				}
				if q&1 != 0 {
					a = -a
				}
				if a != w[q-i] || b != w[i+1] {
					t.Fatal("reconstruction", r, i)
				}
			}
			count++
		}
	}
	t.Log("all parity patterns", count)
}
