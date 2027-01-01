package digitwork

import (
	"math"
	"math/rand"
	"testing"
)

func energyAbs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

func energyCentered(x, base int) int {
	y := x % base
	if y > base/2 {
		y -= base
	} else if y < -(base / 2) {
		y += base
	}
	return y
}

func energyPair(x, y, b int) (int, int, int) {
	r := energyCentered(x, b)
	u := y + (x-r)/b
	s := energyCentered(u, b)
	return r, s, (u - s) / b
}

func TestEnergyCarryInequality(t *testing.T) {
	for _, b := range []int{3, 5, 7, 9, 65, 127, 207, 257} {
		for prev := -12; prev <= 12; prev++ {
			for next := -12; next <= 12; next++ {
				d := energyAbs(next) - energyAbs(prev)
				lower := b * d
				if d < 0 {
					lower = (b - 2) * d
				}
				for r := -(b / 2); r <= b/2; r++ {
					x := r + b*next - prev
					if x*x-r*r < lower || energyCentered(x+prev, b) != r {
						t.Fatalf("b=%d incoming=%d outgoing=%d x=%d r=%d", b, prev, next, x, r)
					}
				}
			}
		}
	}
}

func TestEnergyCounterexamples(t *testing.T) {
	// With a final conversion to float32 the two different energies coincide.
	r, s, _ := energyPair(129, 127, 257)
	real := 1023*(128*128+128*128) + 129*129 + 127*127
	seen := 1023*(128*128+128*128) + r*r + s*s
	if real-seen != 2 || float32(real) != float32(seen) {
		t.Fatalf("float32 counterexample disappeared: %d and %d", real, seen)
	}
	// Including the unconstrained top digit conceals the carry.
	r, s, carry := energyPair(0, 129, 257)
	if carry != 1 || r*r+s*s+(128+carry)*(128+carry) != 129*129+128*128 {
		t.Fatal("top digit must not be included")
	}
	// Ties to even with b=256 produce both signs of discrepancy.
	difference := 0
	for _, middle := range []int{-1, -1, -1, 1} {
		z := 128 + 256*middle
		q := int(math.RoundToEven(float64(z) / 256))
		y := z - 256*q
		if y != -128 || q == middle {
			t.Fatal("unexpected even-base result")
		}
		difference += 128*128 + middle*middle - y*y - q*q
	}
	if difference != 0 {
		t.Fatalf("even-base difference=%d", difference)
	}
}

// A is 2R x K (low, middle concatenated). The two upper triangles
// are reduced in matching 4x4 tiles, including both halves on diagonal tiles.
func energyTrace(a, b []int, m, k, n int) int64 {
	var out int64
	for u := 0; u < k; u += 4 {
		for v := u; v < k; v += 4 {
			var tile int64
			for i := u; i < u+4 && i < k; i++ {
				for j := v; j < v+4 && j < k; j++ {
					g, h := 0, 0
					for d := 0; d < m; d++ {
						g += a[d*k+i] * a[d*k+j]
					}
					for d := 0; d < n; d++ {
						h += b[i*n+d] * b[j*n+d]
					}
					tile += int64(g) * int64(h)
				}
			}
			out += tile
			if u != v {
				out += tile
			}
		}
	}
	return out
}

func TestEnergyTrace(t *testing.T) {
	rng := rand.New(rand.NewSource(123))
	for _, radix := range []int{3, 5, 7, 13, 65} {
		for k := 1; k <= 31; k++ {
			const rows, n = 5, 9
			a, b := make([]int, 2*rows*k), make([]int, k*n)
			for i := range a {
				a[i] = rng.Intn(3) - 1
			}
			for i := range b {
				b[i] = rng.Intn(3) - 1
			}
			var truth, decoded int64
			errors := 0
			for i := 0; i < rows; i++ {
				for j := 0; j < n; j++ {
					x, y := 0, 0
					for d := 0; d < k; d++ {
						x += a[i*k+d] * b[d*n+j]
						y += a[(i+rows)*k+d] * b[d*n+j]
					}
					r, s, _ := energyPair(x, y, radix)
					truth += int64(x*x + y*y)
					decoded += int64(r*r + s*s)
					if r != x || s != y {
						errors++
					}
				}
			}
			gram := energyTrace(a, b, 2*rows, k, n)
			if truth != gram || (gram == decoded) != (errors == 0) || gram-decoded < int64(2*errors) {
				t.Fatalf("k=%d radix=%d gram=%d truth=%d decoded=%d errors=%d", k, radix, gram, truth, decoded, errors)
			}
		}
	}
}

func TestEnergyRadices(t *testing.T) {
	for _, p := range [][2]int{{288, 239}, {320, 225}, {384, 207}, {448, 191}, {512, 179}, {704, 153}, {768, 147}, {1024, 127}} {
		k, b := p[0], p[1]
		zmax := k * (1 + b + b*b)
		if zmax > 1<<24 {
			t.Fatalf("zmax=%d", zmax)
		}
		for _, d := range []int{b, b * b} {
			u := float64(float32(1) / float32(d))
			if float64(zmax)*math.Abs(1-float64(d)*u) >= .5 {
				t.Fatalf("reciprocal bound failed, k=%d b=%d d=%d", k, b, d)
			}
			for _, q := range []int{-zmax/d + 1, -2, -1, 0, 1, 2, zmax/d - 1} {
				for _, r := range []int{-d / 2, -1, 0, 1, d / 2} {
					z := q*d + r
					const bias = 1.5 * (1 << 23)
					got := int(float32(math.FMA(float64(z), u, bias)) - bias)
					if got != q {
						t.Fatalf("z=%d d=%d q=%d got=%d", z, d, q, got)
					}
				}
			}
		}
	}
}

func mixedCenter(z, b int) int {
	x := z % b
	if x > (b-1)/2 {
		x -= b
	}
	if x < -b/2 {
		x += b
	}
	return x
}
func mixedScore(x, b int) int { return x * (x + 1 - b%2) }

func TestEnergyGeneralRadix(t *testing.T) {
	// A local potential telescopes for arbitrary positive integer radices.
	for b := 2; b <= 43; b++ {
		for incoming := -11; incoming <= 11; incoming++ {
			for out := -11; out <= 11; out++ {
				for r := -b / 2; r <= (b-1)/2; r++ {
					x := r + b*out - incoming
					difference := mixedScore(x, b) - mixedScore(r, b)
					bound := b * (energyAbs(out) - energyAbs(incoming))
					if mixedCenter(x+incoming, b) != r || difference < bound ||
						(out == 0 && incoming != 0 && difference == bound) {
						t.Fatal(b, incoming, out, r, x, difference, bound)
					}
				}
			}
		}
	}
	for b := 2; b <= 9; b++ {
		for c := 2; c <= 9; c++ {
			for x := -20; x <= 20; x++ {
				for y := -20; y <= 20; y++ {
					r := mixedCenter(x, b)
					s := mixedCenter(y+(x-r)/b, c)
					delta := c*(mixedScore(x, b)-mixedScore(r, b)) + b*(mixedScore(y, c)-mixedScore(s, c))
					if delta < 0 || (delta == 0) != (x == r && y == s) {
						t.Fatal(b, c, x, y, r, s, delta)
					}
				}
			}
		}
	}
	// Equal weights do not work for arbitrary different odd bases.
	x, y := 2, 1
	r := mixedCenter(x, 3)
	s := mixedCenter(y+(x-r)/3, 5)
	if x*x+y*y != r*r+s*s || (x == r && y == s) {
		t.Fatal(x, y, r, s)
	}
}
