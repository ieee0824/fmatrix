package digitwork

import (
	"math/big"
	"math/bits"
	"math/rand"
	"testing"
)

// One output column has 384 primary integers. Each auxiliary block is
// independent and starts at a 64-bit word boundary.
type quartetJointBlock struct{ count, groups, words int }

type quartetJointPlan struct {
	name                                string
	k, a, b, high, sigma, m, inverse    int64
	minBits, spanBits, words, divisions int
	blocks                              []quartetJointBlock
}

var quartetJointPlans = []quartetJointPlan{
	{"original", 1024, 1, 8, 16375, 17, 259, 162, 7298, 7303, 115, 1105, []quartetJointBlock{{31, 10, 3}, {2, 37, 11}}},
	{"scaled", 1024, 17, 8, 16358, 2, 257, 3823, 7298, 7299, 115, 1105, []quartetJointBlock{{31, 10, 3}, {2, 37, 11}}},
	{"k640", 640, 59, 22, 26117, 35, 63, 169, 6257, 6260, 98, 2592, []quartetJointBlock{{6, 47, 12}, {2, 51, 13}}},
	{"k768", 768, 112, 15, 21711, 12, 109, 6511, 6660, 6665, 105, 792, []quartetJointBlock{{33, 11, 3}, {3, 7, 2}}},
	{"k1152", 1152, 37, 7, 14507, 44, 367, 1940, 7558, 7562, 119, 2394, []quartetJointBlock{{6, 29, 9}, {5, 42, 13}}},
}

type quartetJointPoint [4]int64

func (p quartetJointPlan) radix() int64 { return p.m * (2*p.k + 1) }
func (p quartetJointPlan) bound() int64 { return (1 + p.sigma + p.m) * p.k }

func (p quartetJointPlan) encode(v quartetJointPoint) (int64, int64) {
	x, y, h, z := v[0], v[1], v[2], v[3]
	return p.a*x + p.b*y + p.high*h, p.sigma*h - x + p.m*z
}

func quartetJointMod(x, d int64) int64 {
	if x %= d; x < 0 {
		x += d
	}
	return x
}

func quartetJointCeil(x, d int64) int64 {
	return x/d + min(1, max(0, x%d))
}

// r is the low residue of the biased, nonnegative block. Its carry
// into the next group must be removed from the multiword quotient.
func (p quartetJointPlan) decode(primary, r int64) (quartetJointPoint, uint64) {
	d, period := 2*p.k+1, p.a*p.m
	h0 := quartetJointCeil(primary-(p.a+p.b)*p.k, p.high)
	u0 := quartetJointCeil(primary+p.a*(p.sigma*h0-p.k), p.b)
	t := primary + p.a*(r-p.bound()) - p.b*u0
	delta := quartetJointMod(t, period) * p.inverse % period
	u := u0 + delta
	y := quartetJointMod(u+p.k, d) - p.k
	h := (u - y) / d
	x := (primary - p.b*y - p.high*h) / p.a
	z := (t - p.b*delta) / period
	var carry uint64
	if z < -p.k {
		z += d
		carry = 1
	}
	return quartetJointPoint{x, y, h, z}, carry
}

// 2*V*(1+Q+...+Q^(g-1)) is the largest unsigned value, including
// the bias. Its bit length is the fixed width needed for this encoding.
func (p quartetJointPlan) widths(n int) []int {
	out := make([]int, n+1)
	q, twice := big.NewInt(p.radix()), big.NewInt(2*p.bound())
	var span big.Int
	for g := 1; g <= n; g++ {
		span.Mul(&span, q).Add(&span, twice)
		out[g] = span.BitLen()
	}
	return out
}

func TestQuartetJointBounds(t *testing.T) {
	for _, p := range quartetJointPlans {
		t.Run(p.name, func(t *testing.T) {
			d := 2*p.k + 1
			jump := 2 * (p.a + p.b) * p.k / p.high
			if (p.a+p.b+p.high)*p.k > 1<<24 || p.high != p.b*d-p.a*p.sigma ||
				2*p.k+p.sigma*jump >= p.b*p.m || p.bound() >= p.radix() ||
				p.b*p.inverse%(p.a*p.m) != 1 {
				t.Fatal("primary, interval or inverse bound")
			}
			// Smallest B with (2^25+1)^384 * 2^B >= (2K+1)^1536.
			answers := new(big.Int).Exp(big.NewInt(d), big.NewInt(1536), nil)
			main := new(big.Int).Exp(big.NewInt((1<<25)+1), big.NewInt(384), nil)
			lower := new(big.Int).Sub(answers, big.NewInt(1))
			lower.Quo(lower, main)
			width := p.widths(384)
			if lower.BitLen() != p.minBits || (lower.BitLen()+63)/64 != p.words || width[384] != p.spanBits {
				t.Fatalf("minimum bits=%d span bits=%d", lower.BitLen(), width[384])
			}
			groups, words, divisions := 0, 0, 0
			for _, block := range p.blocks {
				if (width[block.groups]+63)/64 != block.words {
					t.Fatalf("block %+v needs %d bits", block, width[block.groups])
				}
				groups += block.count * block.groups
				words += block.count * block.words
				for g := 1; g <= block.groups; g++ {
					divisions += block.count * ((width[g] + 63) / 64)
				}
			}
			if groups != 384 || words != p.words || divisions != p.divisions {
				t.Fatalf("groups=%d words=%d divisions=%d", groups, words, divisions)
			}
		})
	}
}

// Witness m distinct triples at one fixed primary for every plan.
// The free last coordinate multiplies their number by D. Only the
// k768 plan saves a bit by reducing the full column modulo Q^384.
func TestQuartetJointFixedPrimary(t *testing.T) {
	for _, p := range quartetJointPlans {
		var start int64
		if p.a == 1 {
			start = 896
		}
		d := 2*p.k + 1
		for j := int64(0); j < p.m; j++ {
			u := start + p.a*j
			h := (u + p.k) / d
			y := u - d*h
			x := p.k - p.b*j + p.sigma*h
			point := quartetJointPoint{x, y, h, 0}
			for _, value := range point {
				if value < -p.k || value > p.k {
					t.Fatalf("%s witness %d out of range %v", p.name, j, point)
				}
			}
			if primary, _ := p.encode(point); primary != p.a*p.k+p.b*start {
				t.Fatalf("%s witness %d changed the primary", p.name, j)
			}
		}
		states := new(big.Int).Exp(big.NewInt(p.radix()), big.NewInt(384), nil)
		bits := states.Sub(states, big.NewInt(1)).BitLen()
		want := p.spanBits
		if p.k == 768 {
			want--
		}
		if bits != want {
			t.Fatalf("%s fixed primary needs %d bits, want %d", p.name, bits, want)
		}
	}
}

// Fix Z=8192. Independently enumerate all valid x,y,h and all z to
// show the original primary really has a fiber of size Q. Both the
// signed inverse from the derivation and the biased inverse must work.
func TestQuartetJointFiber(t *testing.T) {
	p := quartetJointPlans[0]
	const primary, k, d, q = 8192, 1024, 2049, 259 * 2049
	seen := make([]bool, q)
	count := 0
	for h := int64(0); h <= 1; h++ {
		for y := int64(-k); y <= k; y++ {
			x := primary - 8*y - 16375*h
			if x < -k || x > k {
				continue
			}
			for z := int64(-k); z <= k; z++ {
				want := quartetJointPoint{x, y, h, z}
				v := 17*h - x + 259*z
				r := quartetJointMod(v, q)
				if seen[r] {
					t.Fatalf("repeated residue %d", r)
				}
				seen[r] = true
				count++
				h0 := quartetJointCeil(primary-9216, 16375)
				u0 := quartetJointCeil(primary+17*h0-k, 8)
				u := u0 + quartetJointMod(162*(primary+r)-u0, 259)
				hh := (u + k - quartetJointMod(u+k, d)) / d
				yy := u - d*hh
				xx := primary - 8*yy - 16375*hh
				zz := quartetJointMod(quartetJointMod(r-17*hh+xx, q)/259+k, d) - k
				got, carry := p.decode(primary, (v+p.bound())%q)
				if (quartetJointPoint{xx, yy, hh, zz}) != want || got != want || int64(carry) != (v+p.bound())/q {
					t.Fatalf("residue %d for %v gave %v carry=%d", r, want, got, carry)
				}
			}
		}
	}
	fiber := new(big.Int).Exp(big.NewInt(q), big.NewInt(384), nil)
	if count != q || fiber.BitLen() != 7303 {
		t.Fatalf("fiber count=%d bit length=%d", count, fiber.BitLen())
	}
	// For a block of up to ten whole words, Q^g <= 2^(64w)
	// forces 3g <= 10w. With eleven words the excess is at most 1.
	for w := 1; w <= 11; w++ {
		g := (10*w + 1) / 3
		if w < 11 {
			g = 10 * w / 3
		}
		n := new(big.Int).Exp(big.NewInt(q), big.NewInt(int64(g+1)), nil)
		if n.BitLen() <= 64*w {
			t.Fatalf("unexpected capacity for %d words", w)
		}
	}
}

// Copy the low words, including two's-complement negative values.
func quartetJointWords(x *big.Int, n int) []uint64 {
	var tmp, limb big.Int
	mask := new(big.Int).SetUint64(^uint64(0))
	tmp.Set(x)
	w := make([]uint64, n)
	for i := range w {
		w[i] = limb.And(&tmp, mask).Uint64()
		tmp.Rsh(&tmp, 64)
	}
	return w
}

func (p quartetJointPlan) checkBlock(t *testing.T, w []uint64, main []int64, want []quartetJointPoint) {
	t.Helper()
	width := p.widths(len(main))
	for i, primary := range main {
		n := (width[len(main)-i] + 63) / 64
		var r uint64
		for j := n - 1; j >= 0; j-- {
			w[j], r = bits.Div64(r, w[j], uint64(p.radix()))
		}
		got, carry := p.decode(primary, int64(r))
		if got != want[i] {
			t.Fatalf("group %d got %v want %v", i, got, want[i])
		}
		for j := 0; j < n && carry != 0; j++ {
			w[j], carry = bits.Sub64(w[j], 0, carry)
		}
		if carry != 0 {
			t.Fatal("negative quotient after carry correction")
		}
	}
	for _, limb := range w {
		if limb != 0 {
			t.Fatal("residual words after decoding")
		}
	}
}

func TestQuartetJointBlocks(t *testing.T) {
	for _, p := range quartetJointPlans {
		t.Run(p.name, func(t *testing.T) {
			rng := rand.New(rand.NewSource(307))
			for _, block := range p.blocks {
				g := block.groups
				points, main := make([]quartetJointPoint, g), make([]int64, g)
				q := big.NewInt(p.radix())
				for trial := 0; trial < 40; trial++ {
					var acc big.Int
					for i := g - 1; i >= 0; i-- {
						for j := range points[i] {
							if trial < 16 {
								points[i][j] = (2*int64((trial>>j)&1) - 1) * p.k
							} else {
								points[i][j] = rng.Int63n(2*p.k+1) - p.k
							}
						}
						z, v := p.encode(points[i])
						main[i] = z
						acc.Mul(&acc, q).Add(&acc, big.NewInt(v+p.bound()))
					}
					if acc.BitLen() > 64*block.words {
						t.Fatal("overflow")
					}
					p.checkBlock(t, quartetJointWords(&acc, block.words), main, points)
				}
				// A true ternary product. Accumulate packed rows with a
				// carry chain modulo 2^(64w), independent of the dot oracle.
				clear(points)
				measured := make([]float32, g)
				var bias big.Int
				for i := 0; i < g; i++ {
					bias.Mul(&bias, q).Add(&bias, big.NewInt(p.bound()))
				}
				w := quartetJointWords(&bias, block.words)
				for k := int64(0); k < p.k; k++ {
					b := int64(rng.Intn(3) - 1)
					var row big.Int
					for i := g - 1; i >= 0; i-- {
						var a quartetJointPoint
						for j := range a {
							a[j] = int64(rng.Intn(3) - 1)
							points[i][j] += a[j] * b
						}
						z, v := p.encode(a)
						measured[i] += float32(z) * float32(b)
						row.Mul(&row, q).Add(&row, big.NewInt(v))
					}
					var carry uint64
					for j, limb := range quartetJointWords(&row, block.words) {
						if b == 1 {
							w[j], carry = bits.Add64(w[j], limb, carry)
						} else if b == -1 {
							w[j], carry = bits.Sub64(w[j], limb, carry)
						}
					}
				}
				for i, value := range measured {
					main[i] = int64(value)
					if z, _ := p.encode(points[i]); main[i] != z {
						t.Fatalf("inexact primary %d want %d", main[i], z)
					}
				}
				p.checkBlock(t, w, main, points)
			}
		})
	}
}
