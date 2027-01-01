package digitwork

import (
	"math"
	"math/bits"
	"math/rand"
	"testing"
)

// Standalone scalar reference for ternary A*B, grouped in triples of rows.
// The operation counters exclude the dense oracle and construction of masks.
type decode257Cost struct {
	packed, pairAndOne, slow, parity, words, corrected int
}

func decode257Abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

func decode257Fits(w [3]int) bool {
	return w[0] <= 256 && w[1] <= 256 && w[2] <= 253
}

// Model a binary32 FMA with a binary32 reciprocal. Binary64 rounding
// is far smaller than the proved distance to the half-integer boundary.
func decode257Q(z, d int) int {
	const bias = 1.5 * (1 << 23)
	u := float32(1) / float32(d)
	return int(float32(math.FMA(float64(z), float64(u), bias)) - bias)
}

func decode257Fast(z int) [3]int {
	q, h := decode257Q(z, 257), decode257Q(z, 257*257)
	return [3]int{z - 257*q, q - 257*h, h}
}

func decode257One(z int, w [3]int, a [2][]uint64, b []uint64, c *decode257Cost) [3]int {
	if !decode257Fits(w) {
		panic("unsupported triple")
	}
	c.packed++
	r := decode257Fast(z)
	if decode257Abs(r[0])+w[0] < 257 && decode257Abs(r[1])+w[1] < 257 {
		return r
	}
	c.slow++
	// z can also be reconstructed in int32 after the in-place SIMD stores.
	z = r[0] + 257*(r[1]+257*r[2])
	for d := 0; d < 2; d++ {
		x := z % 257
		if x > 128 {
			x -= 257
		} else if x < -128 {
			x += 257
		}
		if decode257Abs(x)+w[d] >= 257 {
			c.parity++
			var parity uint64
			for k, y := range b {
				parity ^= a[d][k] & y
				c.words++
			}
			if bits.OnesCount64(parity)&1 != x&1 {
				c.corrected++
				if x < 0 {
					x += 257
				} else {
					x -= 257
				}
			}
		}
		r[d], z = x, (z-x)/257
	}
	r[2] = z
	return r
}

func TestDecode257Boundaries(t *testing.T) {
	const limit = 256 + 257*256 + 257*257*253
	if limit != 16776445 || limit+257*257 <= 1<<24 {
		t.Fatal("wrong triple range")
	}
	if decode257Fits([3]int{257, 0, 0}) || decode257Fits([3]int{0, 257, 0}) || decode257Fits([3]int{0, 0, 254}) {
		t.Fatal("unsafe support accepted")
	}
	// At W=257 both x=257 and x=-257 have residue 0 and odd parity.
	// At W=256 the candidates always have opposite parity.
	for w := 0; w <= 256; w++ {
		for x := -w; x <= w; x++ {
			s := [2][]uint64{{uint64(x & 1)}, {0}}
			var c decode257Cost
			got := decode257One(x, [3]int{w, 0, 0}, s, []uint64{1}, &c)
			if got != [3]int{x, 0, 0} || (c.parity == 1) != (decode257Abs(x)+w >= 257) {
				t.Fatalf("w=%d x=%d got=%v cost=%+v", w, x, got, c)
			}
		}
	}
	for _, v := range [][3]int{{256, 128, 0}, {-256, -128, 0}, {256, 256, 253}, {-256, -256, -253}, {1, -256, 253}, {-1, 256, -253}} {
		w := [3]int{256, decode257Abs(v[1]), decode257Abs(v[2])}
		s := [2][]uint64{{uint64(v[0] & 1)}, {uint64(v[1] & 1)}}
		z := v[0] + 257*(v[1]+257*v[2])
		var c decode257Cost
		got := decode257One(z, w, s, []uint64{1}, &c)
		if got != v || c.slow != 1 || c.parity == 0 {
			t.Fatalf("propagation z=%d got=%v want=%v cost=%+v", z, got, v, c)
		}
	}
	const bias = float32(1.5 * (1 << 23))
	const z = 8454401 // (-128, 1, 128)
	u := float32(1) / 257
	separate := int(float32(float32(z*u)+bias) - bias)
	if separate != 32896 || decode257Q(z, 257) != 32897 {
		t.Fatal("lost double-rounding counterexample")
	}
}

func TestDecode257Matrix(t *testing.T) {
	rng := rand.New(rand.NewSource(257))
	const groups, n = 8, 19
	for _, k := range []int{224, 256, 288, 320, 342, 384, -256, -257} {
		forced := k < 0
		k = decode257Abs(k)
		words := (k + 63) / 64
		b := make([]int, k*n)
		bm := make([]uint64, n*words)
		for i := range b {
			b[i] = rng.Intn(3) - 1
			if forced {
				b[i] = 1 - 2*((i%n)&1)
			}
			if b[i] != 0 {
				bm[(i%n)*words+(i/n)/64] |= 1 << ((i / n) % 64)
			}
		}
		var c decode257Cost
		for g := 0; g < groups; g++ {
			a := make([]int, 3*k)
			m := [2][]uint64{make([]uint64, words), make([]uint64, words)}
			var w [3]int
			for i := range a {
				d, p := i/k, i%k
				a[i] = rng.Intn(3) - 1
				if forced {
					a[i] = 1
					if d == 2 && p >= 253 {
						a[i] = 0
					}
				}
				if a[i] != 0 {
					w[d]++
					if d < 2 {
						m[d][p/64] |= 1 << (p % 64)
					}
				}
			}
			for j := 0; j < n; j++ {
				var want, got [3]int
				var z, pair, single float32
				for p := 0; p < k; p++ {
					y := b[p*n+j]
					for d := 0; d < 3; d++ {
						want[d] += a[d*k+p] * y
					}
					if decode257Fits(w) {
						z += float32((a[p] + 257*(a[k+p]+257*a[2*k+p])) * y)
					} else {
						pair += float32((a[p] + 4096*a[k+p]) * y)
						single += float32(a[2*k+p] * y)
					}
				}
				if decode257Fits(w) {
					got = decode257One(int(z), w, m, bm[j*words:][:words], &c)
				} else {
					c.pairAndOne++
					q := (int(pair) + 2048) >> 12
					got = [3]int{int(pair) - 4096*q, q, int(single)}
				}
				if got != want {
					t.Fatalf("k=%d group=%d col=%d w=%v got=%v want=%v", k, g, j, w, got, want)
				}
			}
		}
		if c.packed+c.pairAndOne != groups*n || c.words != c.parity*words || c.parity > 2*c.slow || c.slow > c.parity {
			t.Fatalf("counter inconsistency k=%d cost=%+v", k, c)
		}
		if forced && k == 256 && (c.parity != 2*groups*n || c.corrected != c.parity || c.words != 8*groups*n) {
			t.Fatalf("all lower digits should require correction, got %+v", c)
		}
		if forced && k == 257 && c.pairAndOne != groups*n {
			t.Fatal("expected rejected triples")
		}
		t.Logf("k=%d forced=%v dense MACs=%d method MACs=%d masks=%d bytes cost=%+v",
			k, forced, 3*groups*n*k, (c.packed+2*c.pairAndOne)*k, (2*groups+n)*words*8, c)
	}
}
