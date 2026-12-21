package main

import (
	"math"
	"math/rand/v2"
	"strings"
	"testing"
)

func TestVerifyStrips(t *testing.T) {
	rng := rand.New(rand.NewPCG(111, 121))
	const m, k = 3, 151
	for _, n := range []int{1, 127, 128, 129, 259} {
		a, b := make([]float32, m*k), make([]float32, k*n)
		for _, x := range [][]float32{a, b} {
			for i := range x {
				x[i] = rng.Float32()*2 - 1
			}
		}
		reply := make([]byte, 16)
		want := 0.
		for i := range m {
			for j := range n {
				sum, norm := 0., 0.
				for l := range k {
					x := float64(a[i*k+l]) * float64(b[l*n+j])
					sum += x
					norm += math.Abs(x)
				}
				reply = le.AppendUint32(reply, math.Float32bits(float32(sum)))
				want = max(want, math.Abs(sum-float64(float32(sum)))/max(1e-30, norm))
			}
		}
		if got, err := verify(reply, a, b, m, k, n); err != nil || got != want {
			t.Fatal(got, want, err)
		}
		if _, err := verify(reply[:len(reply)-4], a, b, m, k, n); err == nil {
			t.Fatal("short matrix")
		}
		le.PutUint32(reply[len(reply)-4:], 0x7fc00000)
		if _, err := verify(reply, a, b, m, k, n); err == nil || !strings.Contains(err.Error(), "wrong product at 2,") {
			t.Fatal("missing NaN detection", err)
		}
	}
}
