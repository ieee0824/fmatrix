package main

import (
	"slices"
	"testing"
)

// Unsigned arithmetic modulo 2^64. A pivot is one row of the
// augmented matrix, shared by all columns.
func denseSign(x uint64, minus bool) uint64 {
	if minus {
		return -x
	}
	return x
}

// Align y with a single signed copy of x. With pivots, use the
// observed difference instead of each group's mode. No offset for g=0.
func denseMiss(x, y []uint64, group []int, g int, piv []int, minus bool) int {
	h := len(x)
	if g == 0 || piv != nil {
		for i, a := range x {
			var offset uint64
			if g != 0 {
				p := piv[group[i]]
				offset = y[p] - denseSign(x[p], minus)
			}
			if y[i]-denseSign(a, minus) == offset {
				h--
			}
		}
		return h
	}
	for j := range g {
		f := make(map[uint64]int)
		best := 0
		for i, a := range x {
			if group[i] == j {
				key := y[i] - denseSign(a, minus)
				f[key]++
				best = max(best, f[key])
			}
		}
		h -= best
	}
	return h
}

// Check p >= (eta/(1+eta))^s without floating point. The mean bound
// uses a=2 after lifting and a=s+1 for the rational block oracle.
func denseFrameLaw(t *testing.T, d, s, a int, hist []int) {
	t.Helper()
	n, sum := 0, 0
	for h, count := range hist {
		if count > 0 && h < d {
			t.Fatalf("distance %d below optimum %d", h, d)
		}
		n += count
		sum += h * count
	}
	if n == 0 || sum > n*a*d {
		t.Fatalf("mean bound: D=%d, a=%d, counts=%v", d, a, hist)
	}
	for _, k := range []int{1, 2, 4, 8} { // eta=1/k
		ok, den := 0, 1
		for h, count := range hist {
			if k*h <= (k+1)*d {
				ok += count
			}
		}
		for range s {
			den *= k + 1
		}
		if ok*den < n {
			t.Fatalf("probability bound: D=%d, s=%d, k=%d, counts=%v", d, s, k, hist)
		}
	}
}

func TestDenseSignedFrames(t *testing.T) {
	const high = uint64(1) << 63
	values := [...]uint64{0, high, ^uint64(0)}
	cases := 0
	for m, count := 1, 3; m <= 7; m, count = m+1, count*3 {
		g := min(m, 1+m%3)
		for code := range count {
			x, y, group := make([]uint64, m+g), make([]uint64, m+g), make([]int, m+g)
			a := code
			for i := range m {
				group[i] = i % g
				x[i] = uint64(7*i+1) + high
				y[i] = values[a%3] - x[i]
				a /= 3
			}
			for j := range g {
				group[m+j] = j
			}
			for _, rows := range []int{m, m + g} {
				for _, signed := range []bool{false, true} {
					miss := func(p []int) int {
						h := denseMiss(x[:rows], y[:rows], group, g, p, false)
						if signed {
							h = min(h, denseMiss(x[:rows], y[:rows], group, g, p, true))
						}
						return h
					}
					hist, piv := make([]int, rows+1), make([]int, g)
					var visit func(int)
					visit = func(j int) {
						if j == g {
							hist[miss(piv)]++
							return
						}
						for i := range rows {
							if group[i] == j {
								piv[j] = i
								visit(j + 1)
							}
						}
					}
					visit(0)
					denseFrameLaw(t, miss(nil), g, 2, hist)
					cases++
				}
			}
		}
	}
	if cases != 13116 {
		t.Fatal(cases)
	}
	// The first group requires + and the second requires -. Allowing
	// different signs per group would silently give distance zero.
	x, y := []uint64{0, 1, 0, 1}, []uint64{0, 1, 0, ^uint64(0)}
	for _, minus := range []bool{false, true} {
		if denseMiss(x, y, []int{0, 0, 1, 1}, 2, nil, minus) != 1 {
			t.Fatal("independent signs were allowed")
		}
		if denseMiss(x, y, nil, 0, nil, minus) != 1 {
			t.Fatal("shift-free mismatch")
		}
	}
}

func TestDenseBlockFrames(t *testing.T) {
	b, items := blockExample()
	for i, x := range items {
		for j, y := range items[:i] {
			s := b.n + x.n
			d := blockPairOracle(b, x, y).distance
			hist := make([]int, b.m+1)
			blockOrders(b.m, func(order []int) {
				u := blockNormal(b, x, order, false)
				v := blockNormal(b, y, order, true)
				hist[blockDistance(u.n, v.n)]++
			})
			denseFrameLaw(t, d, s, s+1, hist)
			if i == 2 && j == 1 && d != 0 {
				t.Fatal("equivalent rational blocks were separated")
			}
		}
	}
}

// Every edge chooses its own pivot rows and its own lifts of the two
// endpoints. The same parent is used in different frames. No division.
func TestDenseMixedTransfer(t *testing.T) {
	const high = uint64(1) << 63
	cols := [][]uint64{
		{0, 0, 0, 0, 0, 0, 0, 0},
		{high, 3, 7, 5, 8, ^uint64(0), 0, 0},
		{0, ^uint64(0), high, 13, 0, 1, 0, 0},
		{high + 5, 4, 7, 4, 0, high, 0, 0},
	}
	group := [...]int{0, 1, 0, 1, 0, 1, 0, 1}
	pivot := [4][2]int{{}, {0, 1}, {6, 3}, {4, 7}}
	parent := [...]int{0, 0, 1, 1}
	for lifts := range 64 {
		for _, width := range []int{1, 4} {
			w := make([]uint64, 4*width)
			want, got := make([]uint64, 6*width), make([]uint64, 6*width)
			bias := make([]uint64, 2*width)
			for v := 1; v <= 3; v++ {
				for j := range width {
					z := high - uint64(9*v+j)
					w[v*width+j] = z
					for i := range 6 {
						want[i*width+j] += cols[v][i] * z
					}
				}
			}
			for v := 3; v > 0; v-- {
				u := parent[v]
				nu, nv := lifts&(1<<(2*v-2)) != 0, lifts&(1<<(2*v-1)) != 0
				neg := nu != nv
				var b [2]uint64
				nz := 0
				for g, p := range pivot[v] {
					b[g] = cols[v][p] - denseSign(cols[u][p], neg)
					if b[g] != 0 {
						nz++
					}
				}
				for i := range 6 {
					g := group[i]
					p := pivot[v][g]
					h := denseSign(cols[v][i]-cols[v][p], nv) - denseSign(cols[u][i]-cols[u][p], nu)
					r := denseSign(h, nv)
					if r != 0 {
						nz++
					}
					// The reverse edge uses the same sign and -sign times
					// each forward coefficient, including the offset.
					if denseSign(cols[v][i]-b[g]-r, neg) != cols[u][i] {
						t.Fatal("edge reversal", lifts, v, i)
					}
					for j := range width {
						got[i*width+j] += r * w[v*width+j]
					}
				}
				if nz != denseMiss(cols[u], cols[v], group[:], 2, pivot[v][:], neg) {
					t.Fatal("augmented row price", lifts, v)
				}
				for j := range width {
					z := w[v*width+j]
					if u != 0 {
						w[u*width+j] += denseSign(z, neg)
					}
					for g, c := range b {
						bias[g*width+j] += c * z
					}
				}
			}
			for i := range 6 {
				for j := range width {
					got[i*width+j] += bias[group[i]*width+j]
				}
			}
			if !slices.Equal(want, got) {
				t.Fatal("transfer", lifts, width)
			}
		}
	}
}
