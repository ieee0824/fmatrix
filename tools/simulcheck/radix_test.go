package simulcheck

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"
)

// Three independent ternary products. In the resulting polynomial
// the diagonal terms have powers 0,2,6. All other pairs have powers
// 1,3,4. One bias per output entry handles every signed coefficient.
type triple [3][]int64

func radixSafe(k int, base int64) bool {
	// Cap the range investigated here so peak itself is safe.
	// Reserve room for subtracting one digit during decoding.
	if k < 1 || base < 5 || base > 625 || int64(k) > (base-1)/4 {
		return false
	}
	peak := 1 + base + base*base*base
	return int64(k) <= (math.MaxInt64-base/2)/peak/peak
}

func pack3(x triple, base int64) []int64 {
	out := make([]int64, len(x[0]))
	for j, src := range x {
		mul := [3]int64{1, base, base * base * base}[j]
		for i, v := range src {
			if v < -1 || v > 1 {
				panic("non-ternary input")
			}
			out[i] += v * mul
		}
	}
	return out
}

// Base 512 has room to bias all seven digits in one int64.
// Other bases use balanced remainders, avoiding bias overflow.
func decode3(p, base int64) [3]int64 {
	if base == 512 {
		const bias int64 = (math.MaxInt64 / 511) * 256
		z := p + bias
		return [3]int64{(z & 511) - 256, ((z >> 18) & 511) - 256, ((z >> 54) & 511) - 256}
	}
	var digits [7]int64
	for j := range digits {
		d := p % base
		if d > base/2 {
			d -= base
		}
		if d < -base/2 {
			d += base
		}
		digits[j] = d
		p = (p - d) / base
	}
	return [3]int64{digits[0], digits[2], digits[6]}
}

func check3(t *testing.T, a, b triple, m, k, n int, base int64) {
	t.Helper()
	if !radixSafe(k, base) {
		t.Fatalf("unsafe k=%d base=%d", k, base)
	}
	p := dense(pack3(a, base), pack3(b, base), m, k, n)
	var y triple
	for h := range y {
		y[h] = make([]int64, m*n)
	}
	for i, v := range p {
		for h, d := range decode3(v, base) {
			y[h][i] = d
		}
	}
	for h := range y {
		want := dense(a[h], b[h], m, k, n)
		if !slices.Equal(y[h], want) {
			t.Fatalf("k=%d base=%d pair=%d got %v want %v", k, base, h, y[h], want)
		}
	}
}

// All 3^6 sign patterns, with every depth entry repeated. For each
// combination the sums attain a corner of their attainable range.
func TestRadixExtremes(t *testing.T) {
	for _, tc := range []struct {
		k    int
		base int64
	}{{127, 512}, {128, 513}, {155, 621}} {
		var a, b triple
		for h := range a {
			a[h] = make([]int64, tc.k)
			b[h] = make([]int64, tc.k)
		}
		for word := range 729 {
			u := word
			for h := range a {
				for j := range tc.k {
					a[h][j] = int64(u%3) - 1
					b[h][j] = int64((u/3)%3) - 1
				}
				u /= 9
			}
			check3(t, a, b, 1, tc.k, 1, tc.base)
		}
	}
}

func TestRadixRectangles(t *testing.T) {
	r := rand.New(rand.NewPCG(2026, 1230))
	draw := func(l int) (v triple) {
		for h := range v {
			v[h] = make([]int64, l)
			for i := range v[h] {
				v[h][i] = int64(r.IntN(3)) - 1
			}
		}
		return
	}
	for k := 1; k <= 155; k++ {
		m, n := 1+r.IntN(13), 1+r.IntN(11)
		a, b := draw(m*k), draw(k*n)
		check3(t, a, b, m, k, n, 4*int64(k)+1)
		if k <= 127 {
			check3(t, a, b, m, k, n, 512)
		}
	}
}

func TestRadixFailures(t *testing.T) {
	// At depth 128 the mixed digit +256 carries into power 2.
	if radixSafe(128, 512) || radixSafe(156, 625) {
		t.Fatal("guard")
	}
	p := int64(128) * (1 + 512) * (1 + 512)
	if x := decode3(p, 512); x != [3]int64{128, 129, 0} {
		t.Fatal(x)
	}
	// Powers 0,1,2 would let A0 B2 land on A1 B1 even at depth one.
	if x := decode3(1<<18, 512); x != [3]int64{0, 1, 0} {
		t.Fatal(x)
	}
}
