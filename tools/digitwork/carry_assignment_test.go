package digitwork

import (
	"math/bits"
	"testing"
)

// Apply this fixed row to the low, middle and high source rows. On
// subtracting the provisional check, the coefficients of a,c are p,q.
type carryWeight struct{ x, y, z int }

func (w carryWeight) pair(b int) (int, int) { return b*w.x - w.y, b*w.y - w.z }
func (w carryWeight) size() int             { return energyAbs(w.x) + energyAbs(w.y) + energyAbs(w.z) }

// Represent one coefficient as an odd multiple of low, the other as an
// odd multiple of high. Both are powers of the same power-of-two radix.
// Signs and which of p,q is larger in absolute value are unrestricted.
func carryEdge(b, low, high int) carryWeight {
	mod := 2 * low
	// Solve b*inv = 1 mod 2*low by lifting one bit at a time.
	inv := 1
	for bit := 1; bit < mod; bit *= 2 {
		if (b*inv-1)&bit != 0 {
			inv += bit
		}
	}
	const limit = 70000 // Each complete witness found below costs less.
	best := carryWeight{limit, 0, 0}
	visit := func(w carryWeight) {
		if w.size() < best.size() {
			best = w
		}
	}
	// The sign of both entries can be flipped to make the designated
	// high coefficient positive. |p|,|q| <= (b+1) times the cost.
	for value := high; value <= (b+1)*best.size(); value += 2 * high {
		center := (value + b/2) / b
		// If b*a-h = value, |h| <= cost, so a is close to value/b.
		for step := 0; step <= 1+best.size()/b; step++ {
			for _, a := range [2]int{center - step, center + step} {
				h := b*a - value
				if energyAbs(a)+energyAbs(h) >= best.size() {
					continue
				}
				// p=value. Choose z nearest zero with b*h-z = low mod 2*low.
				z := energyCentered(b*h-low, mod)
				visit(carryWeight{a, h, z})
				// q=value. Choose x nearest zero with b*x-a = low mod 2*low.
				residue := int((int64(a+low) * int64(inv)) % int64(mod))
				visit(carryWeight{energyCentered(residue, mod), a, h})
			}
		}
	}
	return best
}

func carryAssignment(b, m, g int) []carryWeight {
	n := 2 * g
	power := make([]int, n)
	power[0] = 1
	for i := 1; i < n; i++ {
		power[i] = m * power[i-1]
	}
	edge := make([][]carryWeight, n)
	for i := range n {
		edge[i] = make([]carryWeight, n)
		for j := i + 1; j < n; j++ {
			edge[i][j] = carryEdge(b, power[i], power[j])
		}
	}
	type choice struct{ cost, j int }
	memo := map[int]choice{0: {}}
	var solve func(int) choice
	solve = func(mask int) choice {
		if got, ok := memo[mask]; ok {
			return got
		}
		i := bits.TrailingZeros(uint(mask))
		rest := mask ^ (1 << i)
		best := choice{1 << 28, -1}
		for options := rest; options != 0; options &= options - 1 {
			j := bits.TrailingZeros(uint(options))
			cost := edge[i][j].size() + solve(rest^(1<<j)).cost
			if cost < best.cost {
				best = choice{cost, j}
			}
		}
		memo[mask] = best
		return best
	}
	var path []carryWeight
	for mask := (1 << n) - 1; mask != 0; {
		i := bits.TrailingZeros(uint(mask))
		j := solve(mask).j
		path = append(path, edge[i][j])
		mask ^= 1<<i | 1<<j
	}
	return path
}

// Check the budget without relying on cancellations in either dot.
func carryCheckWeights(t *testing.T, k, b, m, r int, ws []carryWeight) int {
	t.Helper()
	if b%2 != 1 || b < 65 || b > 255 || k*(1+b+b*b) > carryCapacity-512 {
		t.Fatal("main", k, b)
	}
	low := (k + r) / b
	if max(low, (k+r+low)/b) >= m {
		t.Fatal("carry range", k, b, m)
	}
	l, sum := 0, int64(0)
	for _, w := range ws {
		l += w.size()
		sum += int64(r)*int64(energyAbs(w.x)+energyAbs(w.y)) + int64(k+m-1)*int64(energyAbs(w.z))
	}
	if max(int64(l)*int64(k), sum) > carryCapacity {
		t.Fatal("weight budget", k, b, l, sum)
	}
	return l
}

func TestCarryAssignDigits(t *testing.T) {
	for _, c := range [][4]int{{255, 2, 12, 65960}, {177, 4, 6, 31829}, {133, 8, 4, 18113}, {103, 16, 3, 10996}} {
		b, m, g, l := c[0], c[1], c[2], c[3]
		k := carryCapacity / l
		ws := carryAssignment(b, m, g)
		if len(ws) != g || carryCheckWeights(t, k, b, m, b/2+4, ws) != l {
			t.Fatal(c, ws)
		}
		used := make([]bool, 2*g)
		for _, w := range ws {
			p, q := w.pair(b)
			for _, v := range [2]int{p, q} {
				if v == 0 {
					t.Fatal(c, w)
				}
				i := 0
				for v%m == 0 {
					v /= m
					i++
				}
				if v%2 == 0 || i >= len(used) || used[i] {
					t.Fatal(c, w, i, v)
				}
				used[i] = true
			}
		}
		t.Log("b,m,g,L", c, "K", k, ws)
	}
}
