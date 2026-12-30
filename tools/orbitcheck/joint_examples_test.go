package main

import (
	"math/bits"
	"testing"
)

// Root costs from physical rows: independently decide whether to
// predict zero or the unique nonzero symbol in each of two groups.
func TestJointIntegerTrap(t *testing.T) {
	const r = 4
	const m, n = 4 * r, 5 * r
	const all = 1<<m - 1
	const z = 1<<(2*r) - 1
	const a = (1<<r - 1) * (1<<(2*r) + 1)
	matrix := make([]int64, m*n)
	var support [n]int
	for j := range n {
		value := int64(1)
		switch {
		case j < r:
			support[j], value = a, int64(j+3)
		case j < 3*r:
			support[j] = z ^ (1 << (j - r))
		default:
			support[j] = 1 << (j - r)
		}
		for i := range m {
			if support[j]>>i&1 != 0 {
				matrix[i*n+j] = value
			}
		}
	}
	best, ways, winner := 1<<20, 0, 0
	for split := range 1 << (m - 1) {
		cost := 0
		for _, s := range support {
			for _, group := range [2]int{split, all ^ split} {
				ones := bits.OnesCount(uint(s & group))
				zeros := bits.OnesCount(uint(group &^ s))
				cost += 2 * min(ones, 1+zeros)
			}
		}
		if cost < best {
			best, ways, winner = cost, 1, split
		} else if cost == best {
			ways++
		}
	}
	if ways != 1 || winner != z || best != 4*r*r+12*r {
		t.Fatal("unexpected minimum on fixed star", ways, winner, best)
	}
	var roots [n + 1]int
	star, alternative, links := 0, 0, 0
	for _, e := range jointEdges(n, true) {
		x := jointDiff(matrix, m, n, e)
		_, bad := jointTerms(x, z)
		_, good := jointTerms(x, a)
		if e.u == 0 {
			roots[e.v] = 2 * bad
			star += 2 * bad
			if e.v <= r+1 || e.v > 3*r {
				alternative += 2 * good
			}
			continue
		}
		links++
		if 2*bad+1 <= max(roots[e.u], roots[e.v]) {
			t.Fatalf("star not unique: %v weight %d", e, 2*bad+1)
		}
		if e.u == r+1 && e.v <= 3*r && e.sign == 1 {
			alternative += 2*good + 1
		}
	}
	if star != best || links != n*(n-1) || alternative > 20*r-7 || alternative >= star {
		t.Fatal("simultaneous plan", star, links, alternative)
	}
}

// Each column stores one bit mask per group. The first r bad groups
// are indexed by z. Changing to the good groups amounts to transposing
// the r-by-r core, leaving every auxiliary group unchanged.
type jointBinary struct {
	r, p, width, copies int
	sizes               []int
	cols                [][]uint64
}

func jointDot3(x, y int) int {
	dot := 0
	for x != 0 && y != 0 {
		dot += (x % 3) * (y % 3)
		x, y = x/3, y/3
	}
	return dot % 3
}

func jointBinaryMatrix(t *testing.T, r int) jointBinary {
	t.Helper()
	b := jointBinary{r: r, p: 3 * (r - 1) / 2, width: 4 * r, copies: 2 * r}
	if b.copies > 64 {
		t.Fatal("packed fixture only supports r <= 32")
	}
	b.sizes = make([]int, r+3*b.width)
	for j := range b.sizes {
		b.sizes[j] = b.copies
		if j < r {
			b.sizes[j] = r
		}
	}
	for v := 1; v < r; v++ {
		direction := v
		for direction%3 == 0 {
			direction /= 3
		}
		if direction%3 != 1 {
			continue
		}
		for value := range 3 {
			col := make([]uint64, len(b.sizes))
			for a := range r {
				if jointDot3(a, v) == value {
					for z := range r {
						col[z] |= uint64(1) << a
					}
				}
			}
			b.cols = append(b.cols, col)
		}
	}
	if len(b.cols) != b.p {
		t.Fatal("directions", len(b.cols), b.p)
	}
	seen := make(map[[2]int]bool)
	for z := range r {
		for j := range b.width {
			col := make([]uint64, len(b.sizes))
			col[z] = uint64(1)<<r - 1
			var groups [3]int
			for l := range 3 {
				g := r + l*b.width + (j+l*z)%b.width
				col[g] = uint64(1)<<b.copies - 1
				for _, prev := range groups[:l] {
					pair := [2]int{prev, g}
					if seen[pair] {
						t.Fatal("repeated auxiliary pair", pair)
					}
					seen[pair] = true
				}
				groups[l] = g
			}
			b.cols = append(b.cols, col)
		}
	}
	for k := range b.copies {
		col := make([]uint64, len(b.sizes))
		for g := r; g < len(col); g++ {
			col[g] = uint64(1) << k
		}
		b.cols = append(b.cols, col)
	}
	return b
}

// Count all symbols of a difference or a sum in each group,
// choosing the cheapest shift by explicitly paying for nonzero.
func (b jointBinary) terms(x, y []uint64, sum bool) int {
	terms := 0
	for j, size := range b.sizes {
		var value uint64
		if y != nil {
			value = y[j]
		}
		a := bits.OnesCount64(x[j] &^ value)
		c := bits.OnesCount64(value &^ x[j])
		if sum {
			a, c = a+c, bits.OnesCount64(value&x[j])
		}
		terms += min(a+c, 1+size-a, 1+size-c)
	}
	return terms
}

// Check the pointwise premises of the fixed-star greedy argument
// using physical, uncompressed row distances on the smallest family.
func (b jointBinary) checkGreedy(t *testing.T) {
	t.Helper()
	words := (len(b.cols) + 63) / 64
	var labels, fees []int
	var rows [][]uint64
	for g, size := range b.sizes {
		for k := range size {
			row := make([]uint64, words)
			fee := 0
			for j, col := range b.cols {
				if col[g]>>k&1 != 0 {
					row[j/64] |= uint64(1) << (j % 64)
					fee++
				}
			}
			labels = append(labels, g)
			fees = append(fees, fee)
			rows = append(rows, row)
		}
	}
	for i, row := range rows {
		primary := labels[i] < b.r
		fee, near := b.r+1, 2
		if primary {
			fee, near = b.width+(b.r-1)/2, 2*b.r/3
		}
		if fees[i] != fee || near >= fee {
			t.Fatal("fee", i, fees[i], fee)
		}
		for j, other := range rows[:i] {
			dist := 0
			for w, x := range row {
				dist += bits.OnesCount64(x ^ other[w])
			}
			if dist+min(fees[i], fees[j]) <= max(fees[i], fees[j]) {
				t.Fatal("equal or nested supports", i, j)
			}
			if labels[i] == labels[j] {
				if dist != near {
					t.Fatal("within class", i, j, dist)
				}
			} else if dist <= max(fees[i], fees[j]) {
				t.Fatal("across classes", i, j, dist)
			}
		}
	}
}

func (b jointBinary) checkStar(t *testing.T) {
	t.Helper()
	roots := make([]int, len(b.cols))
	weights := make([]int, len(b.cols))
	for i, x := range b.cols {
		roots[i] = b.terms(x, nil, false)
		for _, mask := range x {
			weights[i] += bits.OnesCount64(mask)
		}
		for j, y := range b.cols[:i] {
			intersection := 0
			for g, mask := range x {
				intersection += bits.OnesCount64(mask & y[g])
			}
			if 3*intersection > min(weights[i], weights[j]) {
				t.Fatal("overlap", i, j, intersection)
			}
			p := min(b.terms(x, y, false), b.terms(x, y, true))
			if 2*p+1 <= 2*max(roots[i], roots[j]) {
				t.Fatal("real edge can replace root", i, j, p)
			}
		}
	}
	// Data-only gain for any subset of a single primary type,
	// ignoring opening fees. This checks the larger of the two gains.
	for subset := uint64(1); subset < uint64(1)<<b.r; subset++ {
		gain, size := 0, bits.OnesCount64(subset)
		for _, x := range b.cols[:b.p] {
			gain += max(0, 2*bits.OnesCount64(x[0]&subset)-size)
		}
		if gain > b.r-1 {
			t.Fatal("data gain", subset, gain)
		}
	}
}

func TestJointBinaryTrap(t *testing.T) {
	for _, r := range []int{9, 27} {
		b := jointBinaryMatrix(t, r)
		star := 0
		for _, col := range b.cols {
			star += 2 * b.terms(col, nil, false)
		}
		if star != r*r*(r+79) {
			t.Fatal("fixed star", r, star)
		}
		if r == 9 {
			b.checkStar(t)
			b.checkGreedy(t)
		}
		// Physically regroup every column and evaluate a feasible tree.
		good := 0
		core := make([]uint64, r)
		for i, col := range b.cols {
			clear(core)
			for z, mask := range col[:r] {
				for mask != 0 {
					core[bits.TrailingZeros64(mask)] |= uint64(1) << z
					mask &= mask - 1
				}
			}
			copy(col[:r], core)
			if i < b.p || i >= b.p+r*b.width || (i-b.p)%b.width == 0 {
				good += 2 * b.terms(col, nil, false)
			} else {
				parent := i - (i-b.p)%b.width
				good += 2*b.terms(col, b.cols[parent], false) + 1
			}
		}
		if good > 103*r*r-8*r || r == 27 && good >= star {
			t.Fatal("refitted groups", r, star, good)
		}
		t.Logf("r=%d fixed=%d feasible=%d", r, star, good)
	}
}
