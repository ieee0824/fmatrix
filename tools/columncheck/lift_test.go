package main

import (
	"math/big"
	"math/rand/v2"
	"testing"
)

func TestLiftWitnesses(t *testing.T) {
	rng := rand.New(rand.NewPCG(37444, 31254))
	var rows, boxes int
	for m := 2; m <= 5; m++ {
		for t0 := 2; t0 <= 3; t0++ {
			for s := 1; s < m; s++ {
				for _, e := range []int{5, 8, 10, 13} {
					c := liftSample(m, t0, s, e)
					rows++
					_, cost, _ := c.summary()
					k := new(big.Int).Rsh(c.q, 1)
					x := lzeros(len(c.columns))
					buf := make([]byte, (c.q.BitLen()+7)/8+4)
					for trial := range 60 {
						for i, v := range x {
							if trial < m {
								v.Set(k)
								if c.columns[i][trial].Sign() < 0 {
									v.Neg(v)
								}
							} else if trial < m+2 {
								v.Set(k)
								if trial == m+1 {
									v.Neg(v)
								}
							} else {
								for j := range buf {
									buf[j] = byte(rng.Uint32())
								}
								v.SetBytes(buf)
								v.Mod(v, c.q)
								v.Sub(v, k)
							}
						}
						z := c.encode(x)
						for i, v := range z {
							if new(big.Int).Abs(v).Cmp(ltimes(k, cost)) > 0 {
								t.Fatal("coefficient sum", m, t0, s, e, trial, i)
							}
						}
						got := c.decode(z)
						for j, w := range x {
							if w.Cmp(got[j]) != 0 {
								t.Fatal(m, t0, s, e, trial, j, w, got[j])
							}
						}
						boxes++
					}
				}
			}
		}
	}
	t.Log("witnesses", rows, "inputs", boxes)
}
