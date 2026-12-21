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

func TestEnforceOnceRoundedBytes(t *testing.T) {
	// 10000.0009765625 passes the general norm tolerance but is the
	// adjacent float above the exact answer of this 8-bit dot product.
	r := words(0, 1, 0, 16, math.Float32bits(10000)+1)
	v, err := verifyAll(r, []float32{100}, []float32{100}, 1, 1, 1)
	if err != nil || v.different != 1 || v.checkRounding(13) != nil {
		t.Fatal(v, err)
	}
	for _, mode := range []uint32{7, 15, 21, 22, 26, 27, 29, 30, 31, 32, 33, 34, 52} {
		if v.checkRounding(mode) == nil {
			t.Fatal(mode)
		}
	}
	// An integer above 2^24 can require correct final rounding.
	const k = 1025
	a, b := make([]float32, k), make([]float32, k)
	for i := range k - 1 {
		a[i], b[i] = -128, -128
	}
	a[k-1], b[k-1] = 1, 1
	r = words(0, 1, 0, 16, math.Float32bits(1<<24))
	v, err = verifyAll(r, a, b, 1, k, 1)
	if err != nil || v.different != 0 || v.worst == 0 || v.checkRounding(7) != nil {
		t.Fatal(v, err)
	}
}
