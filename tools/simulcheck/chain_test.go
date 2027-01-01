package main

import (
	"math"
	"math/big"
	"math/rand/v2"
	"testing"
)

func chainPower(b, n int) *big.Int {
	return new(big.Int).Exp(big.NewInt(int64(b)), big.NewInt(int64(n)), nil)
}

func TestChainIntegers(t *testing.T) {
	P, T := chainPower(29, 17), chainPower(9, 26)
	if P.Cmp(T) <= 0 || new(big.Int).Sub(P, T).Cmp(chainPower(9, 25)) <= 0 {
		t.Fatal(P, T)
	}
	hiLo := func(hi, lo int64) *big.Int {
		z := new(big.Int).Mul(big.NewInt(hi), big.NewInt(chainUnit))
		return z.Add(z, big.NewInt(lo))
	}
	if hiLo(chainHigh, 0).Cmp(P) != 0 || hiLo(chainTHi, chainTLo).Cmp(T) != 0 {
		t.Fatal("limb constants")
	}
	var p chainRows
	p.coefficients()
	maxW := 0
	for j, row := range p.coeff {
		w := 0
		for i, x := range row {
			if oddAbs(x) > 14 {
				t.Fatal(i, j, x)
			}
			w += oddAbs(x)
		}
		maxW = max(maxW, w)
	}
	if maxW != 166 || 1024*(30*540+maxW) > 1<<24 {
		t.Fatal(maxW)
	}
	for i := range chainExtra {
		z := big.NewInt(0)
		for j := chainLen - 1; j >= 0; j-- {
			z.Mul(z, big.NewInt(29)).Add(z, big.NewInt(int64(p.coeff[j][i])))
		}
		if z.Mod(z, P).Cmp(chainPower(9, i)) != 0 {
			t.Fatal(i, z)
		}
	}
	gen := rand.New(rand.NewPCG(41289, 105))
	for trial := range 2000 {
		var d [chainLen]int
		z := big.NewInt(0)
		for j := chainLen - 1; j >= 0; j-- {
			d[j] = gen.IntN(2<<25+1) - (1 << 25)
			z.Mul(z, big.NewInt(29)).Sub(z, big.NewInt(int64(d[j])))
		}
		want := z.Mod(z, P)
		got := chainResidue(&d)
		if got.hi < 0 || got.hi >= chainHigh || got.lo < 0 || got.lo >= chainUnit || hiLo(got.hi, got.lo).Cmp(want) != 0 {
			t.Fatal(trial, got, want)
		}
	}
}

// This independent enumeration includes all 17^2*297*17^2 cases,
// not only the carries that occur in uniform random matrices.
func TestChainZero(t *testing.T) {
	count := 0
	for a0 := -8; a0 <= 8; a0++ {
		for c0 := -8; c0 <= 8; c0++ {
			for a1 := -8; a1 <= 8; a1++ {
				for c1 := -9; c1 <= 9; c1++ {
					if oddAbs(121*c1-a1) > 1084 {
						continue
					}
					left := 891*a0 - 254*c0 + 729*a1 - 360*c1
					for a2 := -8; a2 <= 8; a2++ {
						for c2 := -8; c2 <= 8; c2++ {
							count++
							if left-6561*a2+59049*c2 == 0 && (a0|c0|a1|c1|a2|c2) != 0 {
								t.Fatal(a0, c0, a1, c1, a2, c2)
							}
						}
					}
				}
			}
		}
	}
	if count != 24805737 {
		t.Fatal(count)
	}
}

// An unnormalized provisional middle digit can make a completely
// incorrect answer PASS all 34 checks. Simulate a fused reciprocal.
func TestChainCentering(t *testing.T) {
	const b = 121
	for _, h := range []int{-719, -823} {
		z := 544 + b*(1024+b*h)
		near := func(d int) int {
			const bias = 1.5 * (1 << 23)
			return int(float32(math.FMA(float64(z), float64(float32(1)/float32(d)), bias)) - bias)
		}
		q, u := near(b), near(b*b)
		x, y := z-b*q, q-b*u
		if x != 60 || y != -61 {
			t.Fatal(z, q, u, x, y)
		}
		d := chainLinear(0, -889, 7, 0) + chainLinear(1, 544-x, 1024-y, h-u) + chainLinear(2, -127, 1, 0)
		if d != 0 || d-chainLinear(1, 0, b, -1) == 0 {
			t.Fatal(z, d)
		}
	}
}

// Run the original integer product and both halves of the checker with
// different loops. This path needs neither SIMD nor a BLAS library.
func chainReference(t *testing.T, r *rowData, j int) (st chainStats) {
	p := r.chainPlan()
	v := make([]float32, r.m*r.n)
	for i := 0; i < len(p.product)/r.n; i++ {
		for k, coef := range p.left[i*r.k:][:r.k] {
			for c, x := range r.b[j][k*r.n:][:r.n] {
				p.product[i*r.n+c] += coef * float32(x)
			}
		}
	}
	for base := 0; base < p.h; base += chainTile {
		for c := range r.n {
			z := chainColumn{p: p, r: r, dst: v, stats: &st, base: base, col: c, j: j}
			var inner [chainChecks]int
			for i := range chainTile {
				off := (base+i)*r.n + c
				b := chainBase(i)
				x := int(p.product[off])
				lo := centeredOdd(x, b)
				q := (x - lo) / b
				mid := centeredOdd(q, b)
				hi := (q - mid) / b
				for plane, w := range [3]int{lo, mid, hi} {
					v[off+plane*p.h*r.n] = float32(w)
				}
				if i < chainInner {
					inner[i/3] += chainLinear(i%3, lo, mid, hi)
				}
			}
			var d [2][chainLen]int
			active := false
			for side := range 2 {
				prev := 0
				for s, row := range p.coeff {
					current := inner[side*chainLen+s]
					idx := p.h + base/chainTile*chainChecks + side*chainLen + s
					delta := int(p.product[idx*r.n+c]) - 29*current + prev
					for i, x := range row {
						delta -= x * z.digit(chainInner+i, 2-side)
					}
					d[side][s] = delta
					active = active || delta != 0
					prev = current
				}
			}
			if active {
				z.repair(&d)
			}
		}
	}
	for i, x := range r.want[j] {
		if v[i] != float32(x) {
			t.Fatal(j, i, v[i], x, st)
		}
	}
	return
}

func chainFixture(kind, k, n, tiles int) *rowData {
	r := &rowData{m: 3 * chainTile * tiles, k: k, n: n}
	r.a = make([]int8, r.m*k)
	gen := rand.New(rand.NewPCG(uint64(kind+100), uint64(k)))
	for i := range r.m {
		target := gen.IntN(2*k+1) - k
		switch kind {
		case 1:
			target = k
		case 2:
			target = -k
		case 3:
			triple := i % (r.m / 3)
			if triple < 3 {
				target = [3][3]int{{-889, 7, 0}, {544, 1024, -719}, {-127, 1, 0}}[triple][i/(r.m/3)]
			} else {
				target = 0
			}
		case 4:
			target = 0
			if i%(r.m/3) == chainTile-1 {
				target = k
			}
		case 5:
			target = 0
			if i%(r.m/3) == 1 {
				target = [3]int{-544, -1024, 719}[i/(r.m/3)]
			}
		}
		for l := range k {
			if kind == 0 {
				r.a[i*k+l] = int8(gen.IntN(3)) - 1
			} else if l < oddAbs(target) {
				r.a[i*k+l] = 1
				if target < 0 {
					r.a[i*k+l] = -1
				}
			}
		}
	}
	for j := range r.b {
		r.b[j] = make([]int8, k*n)
		for i := range r.b[j] {
			switch i % n {
			case 0:
				r.b[j][i] = 1
			case 1:
				r.b[j][i] = -1
			case 2:
				r.b[j][i] = 0
			default:
				r.b[j][i] = int8(gen.IntN(3)) - 1
			}
		}
	}
	r.reference()
	return r
}

func TestChainPortable(t *testing.T) {
	for _, c := range [][4]int{{0, 1, 7, 1}, {0, 63, 5, 1}, {0, 877, 11, 1}, {0, 1024, 23, 2}, {1, 1024, 4, 1}, {2, 1024, 3, 1}, {3, 1024, 3, 1}, {4, 1024, 3, 1}, {5, 1024, 3, 1}, {6, 1024, 6, 1}, {7, 1024, 9, 1}} {
		r := chainFixture(c[0], c[1], c[2], c[3])
		st := chainReference(t, r, 0)
		t.Log(c, st)
		if (c[0] == 1 || c[0] == 2) && (st.changed < 256 || st.outer == 0 || st.dots == 0) {
			t.Fatal(c, st)
		}
		if c[0] == 3 && st.changed != 6 {
			t.Fatal(c, st)
		}
		if c[0] == 4 && st.changed != 2 {
			t.Fatal(c, st)
		}
	}
}
