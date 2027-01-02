package tritmeta

import (
	"math/big"
	"math/rand/v2"
	"slices"
	"testing"
)

func columnFits(k, n int) bool {
	x := new(big.Int).Exp(big.NewInt(3), big.NewInt(int64(5*n-1)), nil)
	x.Mul(x, big.NewInt(int64(3*(k+1)-10*n)))
	return x.Cmp(new(big.Int).Lsh(big.NewInt(1), uint(8*n))) <= 0
}

// A cap T can share the encoder for height T. An assignment with
// maximum H >= T uses the same code as one with maximum exactly T.
func TestClippedMaximum(t *testing.T) {
	for _, v := range [][3]int{{1024, 1024, 124}, {1536, 1168, 127}, {2048, 1636, 136}, {3072, 2176, 143}} {
		k, limit, n := v[0], v[1], v[2]
		m := NewMaximum(limit)
		if m.Bytes() != n || 5*n > limit || !columnFits(limit, n) || columnFits(limit, n-1) {
			t.Fatal(v, m.Bytes())
		}
		src, dst, out := make([]byte, n), make([]byte, n), make([]byte, n)
		for j := range src {
			src[j] = byte((31*j + 127) % 243)
		}
		for h := 5 * n; h <= k; h++ {
			m.Pack(dst, src, min(h, limit))
			if got := m.Unpack(out, dst); got != min(h, limit) || !slices.Equal(src, out) {
				t.Fatal(v, h, got)
			}
		}
	}
}

// Enumerate the attainable range from both extremes after clipping.
// Several columns can have forced zeros, even in the prefix.
func TestAllClippedPlacements(t *testing.T) {
	for k := 1; k <= 7; k++ {
		for d := 1; d <= k; d++ {
			for limit := d; limit <= k; limit++ {
				target := 3*(limit+1) - 2*d
				for j := 1; j < d; j++ {
					target *= 3
				}
				for a := 0; a <= d; a++ {
					for b := 0; b <= d-a; b++ {
						var counts [3]int
						var total int
						cols := [3]int{a, b, d - a - b}
						var visit func(int, int)
						visit = func(i, w int) {
							if i == d {
								low := slices.Max(counts[:])
								high := 0
								for j := range cols {
									high = max(high, k-cols[j]+counts[j])
								}
								total += w * (min(high, limit) - min(low, limit) + 1)
								return
							}
							c := 0
							if i >= a {
								c++
							}
							if i >= a+b {
								c++
							}
							visit(i+1, w)
							counts[c]++
							visit(i+1, 2*w)
							counts[c]--
						}
						visit(0, 1)
						if total < target || slices.Max(cols[:]) == d && total != target {
							t.Fatal(k, d, limit, cols, total, target)
						}
					}
				}
			}
		}
	}
}

func TestFixedPlans(t *testing.T) {
	var w Fixed
	for k := 512; k <= 3072; k += 5 {
		n := Prefix(k + 1)
		a := w.Init(n, k+1)
		if a.radix != pairRank(n) {
			t.Fatal("uniform", n, k)
		}
		p := NewMaximum(k)
		n = p.Bytes()
		b := w.InitMaximum(n, k)
		if b.p.radix != fourRanks[n/2]*ranks[n-n/2] || b.p.radix != p.p.radix || !slices.Equal(b.p.tree, p.p.tree) {
			t.Fatal("dependent", n, k)
		}
	}
	if got := testing.AllocsPerRun(10, func() { w.Init(155, 3073); w.InitMaximum(151, 3072) }); got != 0 {
		t.Fatal(got)
	}
}

func TestMinimumColumnLength(t *testing.T) {
	var rounded int
	for k := 512; k <= 3072; k++ {
		m := NewMaximum(k)
		n := m.Bytes()
		if 5*n > k || !columnFits(k, n) || columnFits(k, n-1) {
			t.Fatal(k, n)
		}
		if (m.p.labels+2)/3 > exact(n) {
			rounded++
		}
	}
	t.Log("heights where rounding to five full trits would lose a byte", rounded)
	for _, v := range [][2]int{{512, 100}, {1024, 124}, {1536, 135}, {2048, 142}, {3072, 151}} {
		if got := NewMaximum(v[0]).Bytes(); got != v[1] {
			t.Fatal(v, got)
		}
	}
}

// Directly count the distinct maxima compatible with each assignment
// to a fixed subset of positions. The least count is attained by a
// sample in one column when the entire sample can fit there.
func TestAllColumnPlacements(t *testing.T) {
	for k := 1; k <= 6; k++ {
		for n := 2; n <= 5; n++ {
			for d := 1; d <= k; d++ {
				var positions []int
				target := 3*(k+1) - 2*d
				for j := 1; j < d; j++ {
					target *= 3
				}
				minPairs := int(^uint(0) >> 1)
				var choose func(start int)
				choose = func(start int) {
					if len(positions) < d {
						for j := start; j < n; j++ {
							positions = append(positions, j)
							choose(j)
							positions = positions[:len(positions)-1]
						}
						return
					}
					var ones, zeros [5]int
					count := 0
					var assign func(i int)
					assign = func(i int) {
						if i == d {
							count += k + 1 - slices.Max(ones[:n]) - slices.Min(zeros[:n])
							return
						}
						col := positions[i]
						zeros[col]++
						assign(i + 1)
						zeros[col]--
						ones[col]++
						assign(i + 1)
						assign(i + 1)
						ones[col]--
					}
					assign(0)
					minPairs = min(minPairs, count)
					if count < target {
						t.Fatal(k, n, d, positions, count, target)
					}
				}
				choose(0)
				if minPairs != target {
					t.Fatal("attainment", k, n, d)
				}
			}
		}
	}
}

func TestColumnWitness(t *testing.T) {
	rng := rand.New(rand.NewPCG(611231, 731))
	for _, k := range []int{512, 1024, 1152, 1466, 1536, 2048, 2396, 3072} {
		m := NewMaximum(k)
		n := m.Bytes()
		src, dst, out := make([]byte, n), make([]byte, n+1), make([]byte, n)
		dst[n] = 254
		round := func(maximum int) {
			m.Pack(dst, src, maximum)
			if got := m.Unpack(out, dst); got != maximum || !slices.Equal(out, src) || dst[n] != 254 {
				t.Fatal(k, maximum, got)
			}
			if got := m.Unpack(dst, dst); got != maximum || !slices.Equal(dst[:n], src) {
				t.Fatal("in-place unpack")
			}
			m.Pack(dst, dst, maximum)
			if got := m.Unpack(out, dst); got != maximum || !slices.Equal(out, src) {
				t.Fatal("in-place pack")
			}
		}
		for i := range src {
			src[i] = 121
		}
		for h := 0; h <= k; h++ {
			round(h)
		}
		for range 50 {
			count := 0
			for j := range src {
				src[j] = byte(rng.IntN(243))
				for v := src[j]; v != 0; v /= 3 {
					if v%3 == 1 {
						count++
					}
				}
			}
			for _, h := range []int{n*5 - count, n*5 - 1, n * 5, k} {
				round(h)
			}
		}
		for i := range src {
			src[i] = 242
		}
		for j := range 5 * n {
			replace(src, j, 1)
			round(5*n - 1)
			replace(src, j, 2)
		}
	}
}
