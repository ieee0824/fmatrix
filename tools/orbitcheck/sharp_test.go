package main

import (
	"math/bits"
	"slices"
	"testing"
)

// This file is independent of the implementation under test. All field
// elements are residues, including in the signed intermediate differences.
// The moduli in these small examples keep products well inside int64.
func sharpMod(x, p int64) int64 {
	x %= p
	if x < 0 {
		x += p
	}
	return x
}

func sharpInv(x, p int64) int64 {
	if x == 0 {
		panic("zero pivot")
	}
	a := int64(1)
	for e := p - 2; e != 0; e >>= 1 {
		if e&1 != 0 {
			a = a * x % p
		}
		x = x * x % p
	}
	return a
}

// Reduce [B | X] in row order. Each echelon row carries its image in
// the canonical output. A new B pivot has zero image, and a new residual
// pivot gets the next unit vector. A dependent row uses its old expansion.
func sharpNormal(z [][]int64, r int, order []int, p int64) ([][]int64, int) {
	k := len(z[0])
	w := k - r
	basis := make([][]int64, k)
	image := make([][]int64, k)
	out := make([][]int64, len(z))
	rank := 0
	for _, i := range order {
		row := slices.Clone(z[i])
		value := make([]int64, w)
		for j, c := range row {
			if c == 0 {
				continue
			}
			if basis[j] != nil {
				for l := j; l < k; l++ {
					row[l] = sharpMod(row[l]-c*basis[j][l], p)
				}
				for l := range value {
					value[l] = sharpMod(value[l]+c*image[j][l], p)
				}
				continue
			}
			target := make([]int64, w)
			if j >= r {
				target[rank] = 1
				rank++
			}
			inv := sharpInv(c, p)
			for l := j; l < k; l++ {
				row[l] = row[l] * inv % p
			}
			for l := range value {
				value[l] = sharpMod((target[l]-value[l])*inv, p)
			}
			basis[j], image[j] = row, value
			value = target
			break
		}
		out[i] = value
	}
	return out, rank
}

// Enumerate ordered prefixes once each, keeping the unused suffix sorted.
func sharpOrders(m, k int, visit func([]int)) {
	used := make([]bool, m)
	var grow func([]int)
	grow = func(order []int) {
		if len(order) == k {
			for i, ok := range used {
				if !ok {
					order = append(order, i)
				}
			}
			visit(order)
			return
		}
		for i, ok := range used {
			if !ok {
				used[i] = true
				grow(append(order, i))
				used[i] = false
			}
		}
	}
	grow(make([]int, 0, m))
}

func sharpDist(x, y [][]int64) int {
	d := 0
	for i := range x {
		if !slices.Equal(x[i], y[i]) {
			d++
		}
	}
	return d
}

func sharpMST(edges [][]int) int {
	keys := make([]int, len(edges))
	used := make([]bool, len(edges))
	for i := 1; i < len(keys); i++ {
		keys[i] = 1 << 30
	}
	sum := 0
	for range keys {
		u := -1
		for v, c := range keys {
			if !used[v] && (u < 0 || c < keys[u]) {
				u = v
			}
		}
		sum += keys[u]
		used[u] = true
		for v, c := range edges[u] {
			keys[v] = min(keys[v], c)
		}
	}
	return sum
}

func sharpTable(n, initial int) [][]int {
	a := make([][]int, n)
	for i := range a {
		a[i] = make([]int, n)
		for j := range a[i] {
			a[i][j] = initial
		}
	}
	return a
}

// Item 0 is the virtual zero, item 1 the base, and the other m*copies
// items perturb one entry in the last column of the base.
func sharpFamily(m, r, w, copies int, p int64) [][][]int64 {
	k := r + w
	a := int64(1)
	for j := 1; j < k; j++ {
		a *= int64(m - 1)
	}
	step := sharpInv((4*a*a+1)%p, p)
	delta := int64(1)
	items := make([][][]int64, 2+m*copies)
	for v := range items {
		if v >= 2 {
			delta = delta * step % p
		}
		items[v] = make([][]int64, m)
		for t := 0; t < m; t++ {
			row := make([]int64, k)
			power := int64(1)
			for j := range row {
				if v != 0 || j < r {
					row[j] = power
				}
				power = power * int64(t) % p
			}
			if v >= 2 && (v-2)/copies == t {
				row[k-1] = (row[k-1] + delta) % p
			}
			items[v][t] = row
		}
	}
	return items
}

func TestSharpCommonOrder(t *testing.T) {
	const m, copies, p = 7, 2, 1000003
	for k := 1; k <= 3; k++ {
		for r := 0; r < k; r++ {
			w := k - r
			items := sharpFamily(m, r, w, copies, p)
			n := len(items)
			best := sharpTable(n, m+1)
			pairSums := make([]int, n)
			count := 0
			sharpOrders(m, k, func(order []int) {
				count++
				norm := make([][][]int64, n)
				changed := make([]bool, n)
				for v, item := range items {
					var rank int
					norm[v], rank = sharpNormal(item, r, order, p)
					if v == 0 {
						if rank != 0 {
							t.Fatal("virtual zero has nonzero rank")
						}
						continue
					}
					if rank != w {
						t.Fatal("unexpected rank")
					}
					for j, row := range order[:k] {
						for a, z := range norm[v][row] {
							if (j == r+a && z != 1) || (j != r+a && z != 0) {
								t.Fatal("singular ordered prefix")
							}
						}
					}
					changed[v] = v >= 2 && slices.Contains(order[:k], (v-2)/copies)
				}
				table := sharpTable(n, 0)
				for i := 1; i < n; i++ {
					for j := 0; j < i; j++ {
						got := sharpDist(norm[i], norm[j])
						want := 2
						switch {
						case j == 0:
							want = m - r
						case changed[i] || changed[j]:
							want = m - k
						case j == 1 || (i-2)/copies == (j-2)/copies:
							want = 1
						}
						if got != want {
							t.Fatalf("r=%d w=%d order=%v edge=%d,%d: got %d want %d", r, w, order, i, j, got, want)
						}
						table[i][j], table[j][i] = got, got
						c := min(best[i][j], got)
						best[i][j], best[j][i] = c, c
					}
					pairSums[i] += table[1][i]
				}
				if sharpMST(table) != m-r+(k+1)*(m-k)*copies {
					t.Fatal("wrong common-order tree price")
				}
			})
			if count != []int{0, 7, 42, 210}[k] {
				t.Fatal("incomplete enumeration")
			}
			for _, sum := range pairSums[2:] {
				if m*sum != count*(k+1)*(m-k) {
					t.Fatal("wrong pair average")
				}
			}
			if sharpMST(best) != m-r+m*copies {
				t.Fatal("wrong edgewise tree price")
			}
		}
	}
}

// Each row in X is a two-bit word. The nonzero images a,b of the two
// coordinate vectors describe all of GL(2,2) exactly when a != b.
func TestSharpDegeneratePairs(t *testing.T) {
	const m, r, w = 3, 1, 2
	const n = 1 << (m * w)
	trend := [m]int{0, 1, 1}
	type form struct {
		order []int
		rows  [n][][]int64
		rank  [n]int
	}
	var forms []form
	sharpOrders(m, m, func(order []int) {
		f := form{order: slices.Clone(order)}
		for i := 0; i < n; i++ {
			z := make([][]int64, m)
			for j := range z {
				v := i >> (w * j)
				z[j] = []int64{int64(trend[j]), int64(v & 1), int64((v >> 1) & 1)}
			}
			f.rows[i], f.rank[i] = sharpNormal(z, r, order, 2)
		}
		forms = append(forms, f)
	})
	for x := 0; x < n; x++ {
		for y := 0; y < n; y++ {
			// Compute exact agreement masks by all 24 affine actions.
			ok := [1 << m]bool{}
			exact := m + 1
			for a := 1; a <= 3; a++ {
				for b := 1; b <= 3; b++ {
					if a == b {
						continue
					}
					for gamma := 0; gamma <= 3; gamma++ {
						miss := 0
						for j, t0 := range trend {
							z := y >> (w * j)
							v := (z&1)*a ^ ((z>>1)&1)*b ^ t0*gamma
							if v != (x>>(w*j))&3 {
								miss |= 1 << j
							}
						}
						exact = min(exact, bits.OnesCount(uint(miss)))
						for mask := range ok {
							if mask&miss == 0 {
								ok[mask] = true
							}
						}
					}
				}
			}
			sum, best, goodRank := 0, m+1, m
			for _, f := range forms {
				d := sharpDist(f.rows[x], f.rows[y])
				best = min(best, d)
				sum += d
				goodRank = min(goodRank, r+f.rank[x], r+f.rank[y])
				prefix, same := 0, true
				for _, j := range f.order {
					prefix |= 1 << j
					same = same && slices.Equal(f.rows[x][j], f.rows[y][j])
					if same != ok[prefix] {
						t.Fatalf("prefix %d disagrees for %d,%d", prefix, x, y)
					}
				}
			}
			if best != exact || sum > len(forms)*(1+goodRank)*exact {
				t.Fatalf("pair %d,%d: minimum %d vs %d, sum %d", x, y, best, exact, sum)
			}
		}
	}
}

// Every section of the binary constant-shift quotient must choose exactly
// one member of each complementary pair. Check all 256 sections, not just
// the four that set one fixed coordinate to zero.
func TestSharpArbitrarySections(t *testing.T) {
	const m = 4
	const n = 1 << m
	minSum := 1 << 30
	for choice := 0; choice < 1<<(n/2); choice++ {
		var rep [n]int
		for x := 0; x < n; x++ {
			i := min(x, n-1-x)
			rep[x] = i
			if choice&(1<<i) != 0 {
				rep[x] = n - 1 - i
			}
		}
		sum := 0
		for x, y := range rep {
			for i := 0; i < m; i++ {
				sum += bits.OnesCount(uint(y ^ rep[x^(1<<i)]))
			}
		}
		minSum = min(minSum, sum)
	}
	if minSum != n*(2*m-2) {
		t.Fatalf("minimum over sections = %d, want %d", minSum, n*(2*m-2))
	}
}

func TestSharpExactProbability(t *testing.T) {
	factorial := func(n int) int {
		v := 1
		for x := 2; x <= n; x++ {
			v *= x
		}
		return v
	}
	for rank := 2; rank <= 4; rank++ {
		for e := 1; e <= 3; e++ {
			m := rank + e
			x := make([][]int64, m)
			y := make([][]int64, m)
			for i := 0; i < m; i++ {
				x[i] = make([]int64, rank)
				y[i] = make([]int64, rank)
				if i < rank {
					x[i][i], y[i][i] = 1, 1
				} else {
					for j := range y[i] {
						y[i][j] = 1
					}
				}
			}
			exact, total := 0, 0
			sharpOrders(m, m, func(order []int) {
				a, _ := sharpNormal(x, 0, order, 2)
				b, _ := sharpNormal(y, 0, order, 2)
				solved := sharpDist(a, b) == e
				goodFirst := slices.Max(order[:rank]) < rank
				if solved != goodFirst {
					t.Fatalf("rank=%d e=%d order=%v: wrong success event", rank, e, order)
				}
				if solved {
					exact++
				}
				total++
			})
			if exact != factorial(rank)*factorial(e) || total != factorial(m) {
				t.Fatalf("rank=%d e=%d: exact %d/%d", rank, e, exact, total)
			}
		}
	}
}
