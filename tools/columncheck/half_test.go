package main

import (
	"math/big"
	"math/rand/v2"
	"testing"
)

func TestHalfWitnesses(t *testing.T) {
	rng := rand.New(rand.NewPCG(594, 5913))
	count := 0
	for _, v := range halfExamples() {
		if !v.valid() {
			t.Fatal(v.q, v.l)
		}
		k := new(big.Int).Rsh(v.q, 1)
		buf := make([]byte, (v.q.BitLen()+7)/8+4)
		x := lzeros(5)
		small := v.q.Cmp(num(7)) == 0
		discrete := 3125
		if small {
			discrete = 16807
		}
		for trial := range discrete + 128 {
			code := trial
			for _, a := range x {
				switch {
				case trial >= discrete:
					for j := range buf {
						buf[j] = byte(rng.Uint32())
					}
					a.SetBytes(buf)
					a.Mod(a, v.q)
					a.Sub(a, k)
				case small:
					a.SetInt64(int64(code%7 - 3))
					code /= 7
				default:
					d := code%5 - 2
					code /= 5
					a.SetInt64(int64(d))
					if d == 2 {
						a.Set(k)
					} else if d == -2 {
						a.Neg(k)
					}
				}
			}
			got := v.decode(v.encode(x))
			for j, a := range x {
				if a.Cmp(got[j]) != 0 {
					t.Fatal(v.q, v.p, x, got)
				}
			}
			count++
		}
		if v.j.BitLen() >= 45 {
			if gap := v.excess(); gap < 0.61 || gap > 0.62 {
				t.Fatal(v.q, gap)
			}
		}
	}
	t.Log("round trips", count)
}

// The nearest odd p to the asymptotic target is not always safe.
// This pair of legal inputs differs by L in the private digit.
func TestHalfRejectShortSpacing(t *testing.T) {
	v := halfCandidate(num(25), num(5))
	if v.valid() || v.q.Cmp(num(651)) != 0 || v.l.Cmp(num(650)) != 0 {
		t.Fatal(v.q, v.l)
	}
	a := []*big.Int{num(0), num(0), num(325), num(1), num(-2)}
	b := []*big.Int{num(0), num(0), num(-325), num(-1), num(3)}
	x, y := v.encode(a), v.encode(b)
	if x[0].Cmp(y[0]) != 0 || x[1].Cmp(y[1]) != 0 {
		t.Fatal(x, y)
	}
	defer func() {
		if recover() == nil {
			t.Fatal("decoded ambiguous projection")
		}
	}()
	v.decode(x)
}
