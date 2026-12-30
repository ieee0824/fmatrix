package factorgrid

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func TestTernaryRow(t *testing.T) {
	rng := rand.New(rand.NewPCG(283, 8))
	count := 0
	for r, n := 1, 4; r <= 9; r, n = r+1, n*3+1 {
		h, a, f := make([]int64, r+1), make([]int64, r+1), make([]int64, r+1)
		suffix := make([]int64, r)
		out, ref := make([]int64, n), make([]int64, n)
		seen := make(map[string]bool)
		for i := range n {
			ternaryProfile(i, f)
			code, q := 0, 1
			buf := make([]byte, len(f))
			last := int64(0)
			for j, c := range f {
				if c < -1 || c > 1 {
					t.Fatal(r, i, c)
				}
				if c != 0 {
					last = c
				}
				code += int(c) * q
				q *= 3
				buf[j] = byte(c + 1)
			}
			if code != i+1 || last != 1 || seen[string(buf)] {
				t.Fatal("canonical", r, i, f)
			}
			seen[string(buf)] = true
		}
		for z := 0; z <= r+1; z++ {
			clear(h)
			if z > r {
				for j := range h {
					h[j] = int64(rng.Uint64())
				}
			} else {
				h[z] = 1
			}
			for _, paired := range []bool{true, false} {
				clear(a)
				for j := range a {
					for l, v := range h {
						a[j] += v * smallPascal(l, j)
					}
				}
				ternaryRow(out, a, suffix, paired, h[0])
				if !slices.Equal(a, h) {
					t.Fatal("inversion", r, paired, a, h)
				}
				reflectTernary(ref, out)
				for i := range n {
					ternaryProfile(i, f)
					var b, c int64
					for j, v := range h {
						b += v * f[j]
						c += v * f[r-j]
					}
					if b != out[i] || c != ref[i] {
						t.Fatal(r, i, f, paired, out[i], b, ref[i], c)
					}
					count += 2
				}
			}
		}
	}
	t.Log(count, "profile values")
}
