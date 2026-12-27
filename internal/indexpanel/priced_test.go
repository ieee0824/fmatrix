package indexpanel

import (
	"math/bits"
	"math/rand/v2"
	"os"
	"slices"
	"testing"
)

// This oracle uses every start, parent, direction, sign, period and
// end, with coefficient-wise comparisons instead of a suffix index.
func checkPriceAll(x []shiftMask, period int) shiftPrice {
	weight := func(v shiftMask) int { return bits.OnesCount64(v[0]) + bits.OnesCount64(v[1]) }
	m := len(x)
	dp := make([]shiftPrice, m+1)
	for t := m - 1; t >= 0; t-- {
		w := weight(x[t])
		dp[t] = shiftPrice{dp[t+1].size + w + 1, dp[t+1].adds + w}
		for h := 1; h <= period; h++ {
			for p := 0; p < t; p++ {
				for f := 0; f < 4; f++ {
					l := checkShiftPrefix(x, t, p, h, f, m)
					if l <= h {
						continue
					}
					c := 0
					for j := 0; j < h; j++ {
						u, v := x[t+j], x[p+j*(1-(f&2))]
						b := weight(u)
						if f&1 == 0 {
							b = min(b, weight(shiftMask{u[0] ^ v[0], u[1] ^ v[1]}))
						}
						c += b
					}
					for size := h + 1; size <= l; size++ {
						s := dp[t+size]
						y := shiftPrice{s.size + 5 + h + c, s.adds + size + c}
						if y.less(dp[t]) {
							dp[t] = y
						}
					}
				}
			}
		}
	}
	return dp[0]
}

func checkPrices(t *testing.T, x []shiftMask, budgets ...int) {
	t.Helper()
	for h := 1; h <= 2; h++ {
		want := checkPriceAll(x, h)
		for _, probes := range budgets {
			choice, r := priceAll(x, h, probes)
			lo, hi := shiftPrice{r.Lower, r.LowerAdds}, shiftPrice{r.Bytes, r.Adds}
			if hi.less(want) || want.less(lo) || (probes < 0 || r.Capped == 0) && (lo != want || hi != want) {
				t.Fatal("certificate", h, probes, r, want, x)
			}
			if probes >= 0 && r.Inspected > uint64(2*probes*h*len(x)) {
				t.Fatal("cap")
			}
			p := shiftEncode(x, 128, choice, r.Bytes)
			if p.Stats().Adds != r.Adds {
				t.Fatal("operation count")
			}
			for i := 0; i < len(x); {
				c := choice[i]
				if c.length == 0 || c.length > 1 && (int(c.length) <= shiftStep(c.flags) ||
					checkShiftPrefix(x, i, int(c.from), shiftStep(c.flags), int(c.flags), len(x)) < int(c.length)) {
					t.Fatal("source", h, c, x)
				}
				i += int(c.length)
			}
		}
	}
}

func TestPricedOracle(t *testing.T) {
	last := 5
	if os.Getenv("FMATRIX_PRICE") == "full" {
		last = 8
	}
	for n := 1; n <= last; n++ {
		x := make([]shiftMask, n)
		for z := 0; z < 1<<(2*n); z++ {
			for i := range x {
				x[i][0] = uint64(z>>(2*i)) & 3
			}
			checkPrices(t, x, -1, 0, 1)
		}
	}
	rng := rand.New(rand.NewPCG(619, 73))
	for trial := 0; trial < 220; trial++ {
		x := make([]shiftMask, 4+rng.IntN(43))
		for i := range x {
			x[i] = shiftMask{rng.Uint64(), rng.Uint64()}
			switch trial % 4 {
			case 0:
				x[i] = shiftMask{rng.Uint64() & 15, 0}
			case 1:
				if i > 2 {
					x[i] = x[rng.IntN(3)]
				}
			case 2:
				if i >= len(x)/2 {
					x[i] = x[len(x)-1-i]
					x[i][1] |= 1 << 63
				}
			case 3:
				if i >= 2 && i%2 != 0 {
					x[i] = x[i-1]
				}
			}
		}
		checkPrices(t, x, -1, 0, 1, 5, 64)
	}
}

func priceMatrix(x []shiftMask, k int) []int8 {
	left := make([]int8, k*len(x))
	for i, r := range x {
		for j := 0; j < k; j++ {
			left[i*k+j] = int8(r[j>>6] >> (j & 63) & 1)
		}
	}
	return left
}

func TestPricedMixed(t *testing.T) {
	x := []shiftMask{{62}, {255}, {62}, {63}, {0}, {63}}
	rng := rand.New(rand.NewPCG(102, 3))
	inputs := [][]shiftMask{x}
	// Remove bits first from the source, then from the destination.
	// Only the latter also shortens the expensive anchor.
	for test := 0; test < 6; test++ {
		d, from := test%3, 2
		if test >= 3 {
			from = 70
		}
		seq := make([]shiftMask, 72)
		seq[1] = shiftMask{1, 0}
		seq[2] = shiftMask{^uint64(1), (1 << 62) - 1}
		seq[3] = shiftMask{^uint64(0), (1 << 62) - 1}
		seq[68] = shiftMask{0, 1 << 62}
		seq[69] = shiftMask{0, 1 << 63}
		seq[70], seq[71] = seq[2], seq[3]
		for j := 1; j <= d; j++ {
			seq[from][0] &^= 1 << j
			seq[from+1][0] &^= 1 << j
		}
		inputs = append(inputs, seq)
	}
	for z, seq := range inputs {
		checkPrices(t, seq, -1, 0, 2, 32)
		a := priceMatrix(seq, 128)
		p, r, e := PackPriced(a, len(seq), 128, 2, -1)
		if e != nil {
			t.Fatal(e)
		}
		base, e := PackTranslated(a, len(seq), 128, TranslateBlend)
		if e != nil {
			t.Fatal(e)
		}
		diff := [...]int{0, 125, 124, 123, 125, 123, 121}[z]
		if z == 0 && (r.Bytes != 29 || r.Adds != 22) || z > 0 && (base.Bytes()-r.Bytes < diff || base.Stats().Adds-r.Adds < diff) {
			t.Fatal(z, r, base.Bytes(), base.Stats().Adds)
		}
		t.Log("mixed", z, r, base.Bytes(), base.Stats().Adds)
		b := make([]int8, 512)
		for i := range b {
			b[i] = int8(rng.Uint32())
		}
		want := make([]int32, 4*len(seq))
		for i, row := range seq {
			for j := 0; j < 128; j++ {
				if row[j>>6]>>(j&63)&1 == 0 {
					continue
				}
				for lane := range 4 {
					want[4*i+lane] += int32(b[4*j+lane])
				}
			}
		}
		out := make([]int32, len(want))
		if p.Mul4(out, b, nil) != nil || !slices.Equal(out, want) {
			t.Fatal(z, r)
		}
	}
	for _, o := range [][2]int{{0, -1}, {3, -1}, {1, -2}} {
		if _, _, e := PackPriced([]int8{1}, 1, 1, o[0], o[1]); e != ErrShape {
			t.Fatal(o)
		}
	}
	if _, _, e := PackPriced([]int8{2}, 1, 1, 1, 0); e != ErrShape {
		t.Fatal("not binary")
	}
}

func TestPricedFarParents(t *testing.T) {
	n := 257
	if os.Getenv("FMATRIX_PRICE") == "full" {
		n = 32767
	}
	v := make([]shiftMask, 2*n)
	for j := 0; j < n; j++ {
		lo := j / 2
		if j&1 != 0 {
			lo = 65535 - lo
		}
		v[2*j] = shiftMask{0xffff0000 | uint64(lo), 0}
		v[2*j+1] = v[2*j]
	}
	raw := priceMatrix(v, 32)
	for _, limit := range []int{0, 8, 64, -1} {
		p, r, e := PackPriced(raw, len(v), 32, 2, limit)
		if e != nil || p.Stats().Adds != r.Adds || p.Bytes() != r.Bytes {
			t.Fatal(r, e)
		}
		want := shiftPrice{34 + 22 + 7*(n-2), 32 + 18 + 3*(n-2)}
		if (shiftPrice{r.Bytes, r.Adds}).less(want) || want.less(shiftPrice{r.Lower, r.LowerAdds}) ||
			limit < 0 && (r.Bytes != want.size || r.Adds != want.adds) {
			t.Fatal(n, limit, r, want)
		}
		t.Log("far", n, limit, r)
	}
}
