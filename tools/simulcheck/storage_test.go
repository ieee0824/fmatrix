package main

import (
	"math/rand/v2"
	"testing"

	"fmatrix/internal/single"
)

func TestTenTrits(t *testing.T) {
	// Exhaust the two-byte domain of five row pairs, including
	// the output whose digits come from different bytes.
	for i := range 59049 {
		var x [10]int8
		k := i
		for j := range x {
			x[j] = int8(k%3 - 1)
			k /= 3
		}
		s := storeRows(x[:], 2, 5)
		if len(s.five) != 2 || int(s.five[0]) >= 243 || int(s.five[1]) >= 243 {
			t.Fatal(i, s)
		}
		var a, b [5]float32
		readFour(a[:], s.four)
		readFive(b[:], s.five)
		for j := range a {
			if a[j] != b[j] || a[j] != float32(int(x[j])+4096*int(x[j+5])) {
				t.Fatal(i, j, a, b)
			}
		}
	}
}

func TestStoragePadding(t *testing.T) {
	g := rand.New(rand.NewPCG(563, 1))
	for m := 1; m <= 17; m++ {
		for k := 1; k <= 27; k++ {
			x := make([]int8, m*k)
			for i := range x {
				x[i] = int8(g.IntN(3)) - 1
			}
			s := storeRows(x, m, k)
			n := (m + 1) / 2 * k
			if len(s.dense) != (m*k+4)/5 || len(s.four) != (n+1)/2 || len(s.five) != 2*((n+4)/5) {
				t.Fatal(m, k)
			}
			p, a, b := make([]float32, m*k+1), make([]float32, n+1), make([]float32, n+1)
			p[m*k], a[n], b[n] = 3377, 3377, 3377
			readPlain(p[:m*k], s.dense)
			readFour(a[:n], s.four)
			readFive(b[:n], s.five)
			for start := 0; start <= n; start++ {
				for _, stop := range []int{min(n, start+1), min(n, start+9), n} {
					out := make([]float32, stop-start)
					readFiveAt(out, s.five, start)
					for j, v := range out {
						if v != b[start+j] {
							t.Fatal("panel", m, k, start, stop, j)
						}
					}
				}
			}
			if p[m*k] != 3377 || a[n] != 3377 || b[n] != 3377 {
				t.Fatal("overrun", m, k)
			}
			for j, v := range x {
				if p[j] != float32(v) {
					t.Fatal(m, k, j)
				}
			}
			for j := range n {
				w := int(x[j])
				if n+j < len(x) {
					w += 4096 * int(x[n+j])
				}
				if a[j] != float32(w) || b[j] != a[j] {
					t.Fatal(m, k, j)
				}
			}
		}
	}
}

func TestStorageProducts(t *testing.T) {
	if single.SGEMM == nil || storageMethods == nil {
		t.Skip("needs SIMD and Accelerate")
	}
	defer single.Start()()
	for _, c := range []rectCase{{"a", 1, 1, 1, 13}, {"b", 13, 55, 127, 163}, {"c", 128, 128, 128, 553}, {"d", 11, 2047, 3, 568}, {"e", 259, 69, 361, 37}} {
		for _, m := range storageMethods(drawRows(c)) {
			if testing.AllocsPerRun(1, m.Run) != 0 {
				t.Fatal(c, m.Name)
			}
		}
	}
}
