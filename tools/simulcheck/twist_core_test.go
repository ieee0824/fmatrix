package main

import (
	"math"
	"math/rand/v2"
	"testing"
)

func TestTwistSections(t *testing.T) {
	for _, k := range []int{1, 2047, 2560, 2731, 2732, 4096, 5376, 5462, 5463, 8192} {
		a := make([]int8, 2*k)
		for i := range a[:k] {
			a[i] = 1
		}
		end := 0
		s := segments(a, 2, k, twistDepth)
		if len(s) > 3 {
			t.Fatal(k)
		}
		for _, part := range s {
			n := part.end - part.begin
			if n > twistDepth || n < 1 || part.begin != end || part.weights[0] != n || part.peak != n || part.weights[1] != 0 {
				t.Fatal(k, part)
			}
			end = part.end
		}
		if end != k {
			t.Fatal(k, end)
		}
	}
	for _, v := range []float32{float32(math.Inf(1)), float32(math.Inf(-1)), float32(math.NaN())} {
		if _, ok := twistRead(v, scaledUnit); ok {
			t.Fatal(v)
		}
		if _, ok := twistRead(0, v); ok {
			t.Fatal(v)
		}
	}
}

func TestTwistDigits(t *testing.T) {
	rng := rand.New(rand.NewPCG(599, 2048))
	for _, chain := range []bool{false, true} {
		fast, wide, fail := 0, 0, 0
		for trial := range 90000 {
			var sum [5]int32
			var words twistCode
			all := true
			for range 1 + trial%3 {
				weight := rng.IntN(2732)
				if trial%7 == 0 {
					weight = 1919
				}
				var x [5]int32
				for i := range x {
					bound := weight
					if trial%3 == 0 {
						bound = min(weight, 127)
					}
					if trial%3 == 1 {
						bound = min(weight, 341)
					}
					x[i] = int32(rng.IntN(2*bound+1) - bound)
					sum[i] += x[i]
				}
				z := twistEncode(x, chain)
				ok := z.check(weight, chain)
				if weight <= 1919 && z.fast(chain) {
					fast++
					if !ok {
						t.Fatal("fast rejection", x, weight)
					}
				}
				if !ok {
					fail++
					all = false
					continue
				}
				wide++
				if got := z.decode(chain); got != x {
					t.Fatal(x, got, weight)
				}
				words[0] += z[0]
				words[1] += z[1]
			}
			if all && words.decode(chain) != sum {
				t.Fatal(chain, sum, words.decode(chain))
			}
		}
		if fast == 0 || fail == 0 || wide <= fast {
			t.Fatal(fast, fail, wide)
		}
		t.Log(chain, fast, wide, fail)
		for i := range 3 {
			for _, b := range []int32{-1919, -128, 127, 128, 341, 342, 1920} {
				var x [5]int32
				x[i] = b
				z := twistEncode(x, chain)
				if z.fast(chain) != (b >= -128 && b < 128 || b == 1920 && (chain || i != 1)) {
					t.Fatal("mask", i, b, z.fast(chain))
				}
				if z.check(1706, chain) && b >= -1706 && b <= 1706 && z.decode(chain) != x {
					t.Fatal(i, b)
				}
				if b == 1920 && z.check(1920, chain) {
					t.Fatal("support alias")
				}
			}
		}
	}
}
