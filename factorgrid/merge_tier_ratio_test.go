package factorgrid

import (
	"math/big"
	"math/rand/v2"
	"testing"
)

// Four exposure states, all possible subset sizes, no clipping.
type exposure [4]*big.Rat

func exposureGroup(b int, x, z *exposure) *exposure {
	if b == 1 {
		return z
	}
	var v exposure
	for s := range v {
		a, c := s/2, s%2
		for l := range 2 {
			for r := range 2 {
				if r == 1 && z == nil {
					continue
				}
				for k := max(1, l+r); k <= b-2+l+r; k++ {
					bonus := [4]int{max(0, 2*k-3), 2*k - 1 - r, 2*k - 1 - l, 2*k - l - r}
					w := new(big.Rat).SetInt64(int64(bonus[s] - max(0, 2*k+1-b-l-r)))
					if l != 0 {
						w.Add(w, x[2*a+1])
					}
					if r != 0 {
						w.Add(w, z[2+c])
					}
					w.Add(w, new(big.Rat).Mul(x[3], big.NewRat(int64(k-l-r), 1)))
					w.Quo(w, big.NewRat(int64(k), 1))
					if v[s] == nil || v[s].Cmp(w) < 0 {
						v[s] = w
					}
				}
			}
		}
	}
	return &v
}

func exposureSchedule(d int, w []int) *big.Rat {
	if len(w) < 2 {
		return big.NewRat(1, 1)
	}
	x := &exposure{big.NewRat(0, 1), big.NewRat(1, 1), big.NewRat(1, 1), big.NewRat(2, 1)}
	z := x
	if d%w[0] == 1 {
		z = nil
	}
	d = 1 + (d-1)/w[0]
	for _, b := range w[1:] {
		z = exposureGroup(1+(d-1)%b, x, z)
		if d > b {
			x = exposureGroup(b, x, x)
		}
		d = 1 + (d-1)/b
	}
	return new(big.Rat).Add(z[0], big.NewRat(1, 1))
}

func exactFraction(n, r uint64) *big.Rat {
	return new(big.Rat).SetFrac(new(big.Int).SetUint64(n), new(big.Int).SetUint64(r))
}

func TestMergeTierWorstRatio(t *testing.T) {
	if _, _, e := MergeTierWorstRatio(-1, 3); e != ErrShape {
		t.Fatal(e)
	}
	if _, _, e := MergeTierWorstRatio(1, 1); e != ErrShape {
		t.Fatal(e)
	}
	for _, v := range [][4]int{
		{0, 4, 1, 1}, {1, 2, 1, 1}, {4, 2, 2, 1}, {129, 2, 8, 1}, {25, 5, 7, 2},
		{125, 5, 17, 3}, {595, 5, 15, 2}, {596, 5, 91, 12}, {601, 5, 23, 3},
	} {
		n, r, e := MergeTierWorstRatio(v[0], v[1])
		if e != nil || r == 0 || n*uint64(v[3]) != r*uint64(v[2]) {
			t.Fatal(v, n, r, e)
		}
	}
	rng := rand.New(rand.NewPCG(389, 910))
	for trial := range 1600 {
		d := maxBandInt - rng.IntN(maxBandInt)
		if trial < 200 {
			d = trial + 1
		}
		if trial == 201 {
			d = maxBandInt
		}
		b := 2 + rng.IntN(13)
		w := []int{}
		for x := d; x > 1; x = 1 + (x-1)/b {
			w = append(w, b)
		}
		n, r, e := MergeTierWorstRatio(d, b)
		if e != nil || r == 0 {
			t.Fatal(d, b, n, r, e)
		}
		got, want := exactFraction(n, r), exposureSchedule(d, w)
		if got.Cmp(want) != 0 {
			t.Fatal(d, w, got, want)
		}
	}
}
