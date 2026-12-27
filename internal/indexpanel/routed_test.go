//go:build !armprobe

package indexpanel

import (
	"math/rand/v2"
	"os"
	"slices"
	"testing"
)

func TestRoutedOctets(t *testing.T) {
	const m = 257
	for k := 1; k <= 128; k++ {
		raw := make([]int8, m*k+2)
		raw[0], raw[len(raw)-1] = -1, -128
		a := raw[1 : len(raw)-1]
		for i := range a {
			// Across the first 256 rows each full byte pattern appears.
			a[i] = int8(((i/k + 79*((i%k)/8)) >> ((i % k) & 7)) & 1)
		}
		before := slices.Clone(raw)
		got, err := shiftOctets(a, m, k)
		want, refErr := shiftRows(a, m, k)
		if err != nil || refErr != nil || !slices.Equal(got, want) || !slices.Equal(raw, before) {
			t.Fatal("octets", k, err, refErr)
		}
		for j := 0; j < k; j++ {
			bad := slices.Clone(a[:k])
			bad[j] = []int8{-128, -1, 2, 3, 127}[j%5]
			if x, e := shiftOctets(bad, 1, k); e != ErrShape || x != nil {
				t.Fatal("bad bit", k, j, e)
			}
		}
	}
	for _, mk := range [][2]int{{0, 0}, {1, 0}, {0, 1}, {1, 129}, {65536, 1}, {-1, 1}, {1, -1}, {1, 1}} {
		if _, e := shiftOctets(nil, mk[0], mk[1]); e != ErrShape {
			t.Fatal(mk, e)
		}
	}
	for _, order := range []SearchOrder{SearchFence, SearchForward, SearchCarry, SearchBoth, SearchBoth + 1} {
		probes := -2
		if order > SearchBoth {
			probes = -1
		}
		if _, _, e := PackRouted([]int8{1}, 1, 1, order, probes); e != ErrShape {
			t.Fatal(order, probes, e)
		}
		if _, _, e := PackRouted([]int8{2}, 1, 1, order, 0); e != ErrShape {
			t.Fatal(order, e)
		}
	}
}

func TestRoutedPlans(t *testing.T) {
	r := rand.New(rand.NewPCG(522, 883))
	trials := 150
	if os.Getenv("FMATRIX_STEPS") == "full" {
		trials = 2400
	}
	paths := map[string]int{}
	for i := 0; i < trials; i++ {
		m := 1 + r.IntN(54)
		k := 1 + r.IntN(128)
		a := make([]int8, m*k)
		for j := 0; j < m; j++ {
			for c := 0; c < k; c++ {
				v := int8(r.IntN(2))
				switch i % 8 {
				case 1:
					if j >= 3 {
						v = a[(j%3)*k+c]
					}
				case 2:
					if j >= 5 {
						v = a[(j%5)*k+c] ^ int8((j/5)&1)
					}
				case 3:
					if j >= m/2 {
						v = a[(m-1-j)*k+c]
					}
				case 4:
					if c%9 != 0 {
						v = 1
					}
				case 5:
					if c > 2 {
						v = 0
					}
				case 6:
					v = int8((j >> (c % 5)) & 1)
				case 7:
					if j%2 == 1 {
						v = a[(j-1)*k+c]
					}
				}
				a[j*k+c] = v
			}
		}
		x, err := shiftRows(a, m, k)
		if err != nil {
			t.Fatal(err)
		}
		want := checkPriceAll(x, 2)
		fence, info, err := PackFence(a, m, k, -1)
		if err != nil {
			t.Fatal(err)
		}
		for order := SearchFence; order <= SearchBoth; order++ {
			p, stats, e := PackRouted(a, m, k, order, -1)
			if e != nil || p == nil || p.Bytes() != want.size || p.Stats().Adds != want.adds ||
				stats.Bytes != want.size || stats.Adds != want.adds || stats.Path == "" {
				t.Fatal(i, order, m, k, stats, want, e)
			}
			if order == SearchFence && (stats != info || !slices.Equal(p.code, fence.code)) {
				t.Fatal("loader changed plan", i, m, k)
			}
			limit := [4]int{24*m + 1, 21*m + 1, 24*m + 1, 45*m + 2}[order]
			if stats.Tests > limit {
				t.Fatal("shortcut budget", order, m, stats, limit)
			}
			paths[stats.Path]++
			testStepProduct(t, x, p)
			if i%10 == 0 {
				approx, rep, e := PackRouted(a, m, k, order, 8)
				if e != nil || rep.Lower > want.size || rep.Bytes < want.size || rep.Bytes != approx.Bytes() {
					t.Fatal(order, i, e, rep)
				}
				testStepProduct(t, x, approx)
			}
		}
	}
	for _, path := range []string{"steps", "links", "forward", "carry", "suffix"} {
		if paths[path] == 0 {
			t.Fatal("unexercised path", path, paths)
		}
	}
	t.Log("matrices and exact paths", trials, paths)
}
