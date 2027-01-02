package main

import (
	"math/big"
	"os"
	"testing"
)

// Count the positive tail events for sum A_i*(B_i1+...+B_id) exactly.
// Given A_i!=0 the d summands are independent. A_i=0 contributes
// 3^d outcomes to the middle coefficient. All counts are symmetric.
func rePolynomial(d int) []int64 {
	switch d {
	case 1:
		return []int64{2, 5, 2}
	case 2:
		return []int64{2, 4, 15, 4, 2}
	case 3:
		return []int64{2, 6, 12, 41, 12, 6, 2}
	}
	panic("degree")
}

// J.C.P. Miller's recurrence, evaluated only through the central
// coefficient. Keep a circular window and a single cumulative total.
// Divisions, normalization and every requested probability are exact.
func reTails(k, d int, at ...int) map[int]*big.Rat {
	f := rePolynomial(d)
	base := big.NewInt(3)
	total := new(big.Int).Exp(base, big.NewInt(int64((d+1)*k)), nil)
	ans := map[int]*big.Rat{}
	for _, h := range at {
		if h < 0 {
			panic("negative threshold")
		}
		ans[h] = new(big.Rat)
	}
	var terms [7]big.Int
	var factor, tmp, rem, sum big.Int
	for i := 0; i <= k*d; i++ {
		c := &terms[i%len(terms)]
		if i == 0 {
			c.Exp(big.NewInt(f[0]), big.NewInt(int64(k)), nil)
		} else {
			c.SetInt64(0)
			for j := 1; j <= min(i, len(f)-1); j++ {
				factor.SetInt64(int64((k+1)*j-i) * f[j])
				tmp.Mul(&terms[(i-j)%len(terms)], &factor)
				c.Add(c, &tmp)
			}
			factor.SetInt64(int64(i) * f[0])
			c.QuoRem(c, &factor, &rem)
			if rem.Sign() != 0 || c.Sign() < 0 {
				panic("inexact recurrence")
			}
		}
		sum.Add(&sum, c)
		if r := ans[k*d-i]; r != nil {
			r.SetFrac(&sum, total)
		}
	}
	tmp.Lsh(&sum, 1)
	tmp.Sub(&tmp, &terms[(k*d)%len(terms)])
	if tmp.Cmp(total) != 0 {
		panic("distribution mass")
	}
	return ans
}

func reSupportTail() *big.Rat {
	var count, sum big.Int
	for n := twistBase - 2*reWide + 1; n <= rePart; n++ {
		count.Binomial(rePart, int64(n))
		sum.Add(&sum, count.Lsh(&count, uint(n)))
	}
	return new(big.Rat).SetFrac(&sum, new(big.Int).Exp(big.NewInt(3), big.NewInt(rePart), nil))
}
func reTimes(n int, p *big.Rat) *big.Rat {
	return new(big.Rat).Mul(big.NewRat(int64(n), 1), p)
}
func rePlus(a ...*big.Rat) *big.Rat {
	x := new(big.Rat)
	for _, b := range a {
		x.Add(x, b)
	}
	return x
}

func TestRecenterRiskCounts(t *testing.T) {
	// Ordinary polynomial multiplication for the small instances,
	// including zero, both endpoints and an impossible event.
	for d := 1; d <= 3; d++ {
		f := rePolynomial(d)
		dist := []int64{1}
		total := int64(1)
		for k := 1; k <= 8; k++ {
			out := make([]int64, len(dist)+2*d)
			for i, x := range dist {
				for j, y := range f {
					out[i+j] += x * y
				}
			}
			dist = out
			for range d + 1 {
				total *= 3
			}
			var at []int
			for i := range k*d + 2 {
				at = append(at, i)
			}
			tails := reTails(k, d, at...)
			for _, i := range at {
				count := int64(0)
				for _, v := range dist[k*d+i:] {
					count += v
				}
				if tails[i].Cmp(big.NewRat(count, total)) != 0 {
					t.Fatal(k, d, i)
				}
			}
		}
	}
}

// With an independent summation tree, reflection at the first rejected
// node costs a factor of two. Each tail below is one-sided. The two
// contributions inside a main column need not be independent.
func TestRecenterTheory(t *testing.T) {
	if os.Getenv("FMATRIX_RE_THEORY") != "1" {
		t.Skip("opt-in exact counts")
	}
	a := reTails(rePart, 1, 192)
	b := reTails(rePart, 2, 186, 187, 192, 250, 251)
	c := reTails(rePart, 3, 224)
	support := reSupportTail()
	for _, k := range []int{4096, 8192, 16384, 32768} {
		prefix := reTails(k, 1, reFixed, reWide, 1024, 2048)
		steps := reCount(k)
		for _, mode := range []reMode{reCenter, reSupport, reMix, reReset} {
			low := reTimes(12, prefix[reFixed])
			if mode == reSupport {
				low = rePlus(reTimes(12, prefix[reWide]), reTimes(steps-1, support))
			}
			var raw big.Rat
			for i := range steps {
				bound := 1 << 24
				if !mode.reset() && i > 0 {
					bound -= reHalf
				}
				y := func(cut int) int { return (bound-1-rePart-twistBase*cut)/(twistBase*32) + 1 }
				main := b[y(191)]
				residual, other := b[192], main
				if mode == reMix {
					residual, other = c[224], b[y(223)]
				}
				raw.Add(&raw, reTimes(4, rePlus(a[192], main, residual, other)))
			}
			prob := rePlus(low, &raw)
			expected := reTimes(1440*1440/5, prob)
			t.Logf("depth=%d mode=%d low=%s raw=%s groups=%s", k, mode, low.FloatString(18), raw.FloatString(18), expected.FloatString(12))
		}
		pairs := reTimes(1440*1440/2, reTimes(4, rePlus(prefix[1024], prefix[2048])))
		t.Logf("depth=%d pair groups=%s", k, pairs.FloatString(20))
	}
}
