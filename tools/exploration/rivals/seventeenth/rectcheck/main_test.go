package main

import (
	"math/bits"
	"math/rand/v2"
	"testing"
)

// Canonical words are the smaller of the two unsigned complements.
// Compute each score independently from the raw windows, then sum.
func literalExcess(x []byte, b int) int {
	mask := (1 << b) - 1
	f := make([]int, 1<<(b-1))
	for i := 0; i+b <= len(x); i++ {
		n := 0
		for _, v := range x[i : i+b] {
			n = n*2 + int(v)
		}
		f[min(n, mask^n)]++
	}
	z := 0
	for u, w := range f {
		g := 2 * w
		for i := range b {
			other := u ^ (1 << i)
			g += f[min(other, mask^other)]
		}
		z += max(0, g-3)
	}
	return z
}

func TestWindows(t *testing.T) {
	n := 0
	for b := 3; b <= 8; b++ {
		slots := make([]byte, 1<<(b-3))
		for a := range 1 << 11 {
			x := make([]byte, 11)
			for i := range x {
				x[i] = byte(a >> i & 1)
			}
			z := excess(x, 1, 0, b, slots)
			want := literalExcess(x, b)
			if z != want {
				t.Fatal(b, a, want, z)
			}
			n++
		}
	}
	rng := rand.New(rand.NewPCG(19, 91))
	for m := range []int{0, 1, 2} {
		x := make([]byte, []int{3073, 4096, 65535}[m])
		for i := range x {
			x[i] = byte(rng.IntN(2))
		}
		if excess(x, 1, 0, 18, make([]byte, 1<<15)) != literalExcess(x, 18) {
			t.Fatal("18-bit")
		}
	}
	t.Log(n, "binary word assignments and three 18-bit fixtures")
}

// For each binary input of length up to 11, every possible cut, and
// every high/low assignment, the triangle inequality can be checked
// by the distance to its parity prediction, a lower bound on any lift.
func TestParity(t *testing.T) {
	count := 0
	for m := 3; m <= 11; m++ {
		x := make([]byte, m)
		for q := 2; q < m; q++ {
			a := ceil(m, q)
			pred := map[int]bool{}
			for y := range 1 << (q + a) {
				v := 0
				for i := range m {
					v |= ((y >> (i % q)) ^ (y >> (q + i/q))) & 1 << i
				}
				pred[v] = true
			}
			for y := range 1 << m {
				for i := range x {
					x[i] = byte(y >> i & 1)
				}
				v := deltas(x, m, 1)
				odd, full, _ := rectangles(v, q, m)
				// Compute complementary signed distances on original data.
				z := 0
				for i := 0; i+q < m; i += 2 * q {
					for j := 0; j+1 < q && i+j+q+1 < m; j += 2 {
						t := i + j
						d := int(x[t]) - int(x[t+1]) - int(x[t+q]) + int(x[t+q+1])
						z += max(d, -d)
					}
				}
				if full != z || full < odd {
					t.Fatal("signed", m, q, y, odd, full, z)
				}
				for p := range pred {
					if bits.OnesCount(uint(p^y)) < odd {
						t.Fatal("parity", m, q, y, p)
					}
					count++
				}
			}
		}
	}
	t.Log(count, "binary inputs and parity predictions")
}

func TestBound(t *testing.T) {
	rng := rand.New(rand.NewPCG(11, 22))
	n := 0
	for _, m := range []int{18, 31, 65, 100, 1024, 3073, 4096} {
		k := 33
		for _, q := range []int{2, 3, 7, 17, 18, m / 2, m - 1} {
			if q >= m {
				continue
			}
			for noise := range 4 {
				x := make([]byte, m*k)
				l, h := make([]byte, q*k), make([]byte, k*ceil(m, q))
				for i := range l {
					l[i] = byte(rng.IntN(2))
				}
				for i := range h {
					if noise > 0 {
						h[i] = byte(rng.IntN(2))
					}
				}
				w, e := 0, 0
				for _, v := range l {
					w += int(v)
				}
				for _, v := range h {
					w += int(v)
				}
				for i := range m {
					for j := range k {
						p := l[(i%q)*k+j] + h[(i/q)*k+j]
						v := min(p, byte(1))
						if rng.IntN(6) < noise {
							v ^= 1
						}
						x[i*k+j] = v
						e += max(int(v)-int(p), int(p)-int(v))
					}
				}
				z, d1, d2, pairs := windowStats(x, m, k)
				for _, unit := range []int{1, 9} {
					u := 4 + unit*(q+ceil(m, q)) + w + 3*e
					a, b := bound(m, k, z, d1, pairs, unit), bound(m, k, z, d2, pairs, unit)
					if d2 > d1 || b < a || b > u {
						t.Fatal(m, k, q, a, b, u)
					}
					n++
				}
			}
		}
	}
	t.Log(n, "column and aggregate bounds on known predictors")
}
