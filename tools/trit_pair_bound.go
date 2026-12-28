//go:build ignore

// go run tools/trit_pair_bound.go [-audit]
// Finite, integer-only checks for docs/TRIT_PAIR_BOUND.md.
package main

import (
	"flag"
	"fmt"
	"slices"
)

const (
	dim   = 10
	words = 59049 // 3^10
	holes = 256*256 - words
)

type row [dim]byte // sorted, absolute, increasing

func require(ok bool, reason string) {
	if !ok {
		panic(reason)
	}
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

// Fill the bins closest to zero first. Every bin at a multiple of g has
// capacity 256*g. The centered second moment is (2/3) sum of squares.
func minSquares(g int) int {
	left, moment := words, int64(0)
	for j := 0; j <= 127; j += g {
		count := 256 * g
		if j != 0 {
			count *= 2
		}
		use := min(left, count)
		moment += int64(use * j * j)
		left -= use
		if left == 0 {
			return int((3*moment + 2*words - 1) / (2 * words))
		}
	}
	return 128 * 128 // not enough bins even before checking the moments
}

// Grow the histogram from the small end. Counts for a partial sum cannot
// decrease when another trit with a zero option is admitted.
func coefficientRows(g int) []row {
	bound := minSquares(g)
	var bins [dim + 1][255]int
	bins[0][0] = 1
	var result []row
	var w row
	var visit func(h, sum, square, first int)
	visit = func(h, sum, square, first int) {
		if h == dim {
			if square >= bound {
				result = append(result, w)
			}
			return
		}
		left := dim - h
		for x := first; sum+left*x <= 127; x += g {
			// At least x in every position. Concentrating the spare mass
			// in one position maximizes the sum of squares.
			last := 127 - sum - (left-1)*x
			if square+(left-1)*x*x+last*last < bound {
				continue
			}
			p, q := &bins[h], &bins[h+1]
			ok := true
			for i := 0; i <= 2*(sum+x); i++ {
				n := 0
				for _, offset := range [3]int{0, x, 2 * x} {
					if j := i - offset; 0 <= j && j <= 2*sum {
						n += p[j]
					}
				}
				if n > 256*g {
					ok = false
					break
				}
				q[i] = n
			}
			if ok {
				w[h] = byte(x)
				visit(h+1, sum+x, square+x*x, x)
			}
		}
	}
	visit(0, 0, 0, 0)
	return result
}

// Alternative scan: largest coefficient first, weaker moment bound from
// adding uniform noise of width g. Rebuild every histogram at a leaf
// by scattering counts instead of gathering them.
func auditRows(g int, expected []row) {
	if g >= 32 {
		require((2*(127/g)+1)*256*g < words && len(expected) == 0, "large g")
		return
	}
	want := make(map[row]bool)
	for _, w := range expected {
		require(!want[w], "duplicate slope pattern")
		want[w] = true
	}
	bound := int((int64(words)*words - 65536*int64(g*g)) / (8 * 65536))
	var bins [2][255]int
	var w row
	valid := func() bool {
		src, dst := &bins[0], &bins[1]
		src[0] = 1
		size := 1
		for _, value := range w {
			x := int(value)
			clear(dst[:size+2*x])
			for i, count := range src[:size] {
				dst[i] += count
				dst[i+x] += count
				dst[i+2*x] += count
				if dst[i] > 256*g {
					return false
				}
			}
			size += 2 * x
			src, dst = dst, src
		}
		return slices.Max(src[:size]) <= 256*g
	}
	var walk func(left, budget, square, limit, count int)
	walk = func(left, budget, square, limit, count int) {
		if square+budget*limit < bound || (2*(budget/g)+1)*256*g < count {
			return
		}
		if left == 0 {
			if valid() {
				require(want[w], "extra slope pattern in reverse scan")
				delete(want, w)
			}
			return
		}
		for x := min(budget/g*g, limit); x >= 0; x -= g {
			if square+budget*x < bound {
				break
			}
			w[left-1] = byte(x)
			walk(left-1, budget-x, square+x*x, x, count/3)
		}
	}
	walk(dim, 127, 0, 127, words)
	require(len(want) == 0, "missing slope pattern in reverse scan")
}

// IDs represent multisets of magnitudes that can still occur. Missing
// transitions (including |s8(128)|) have ID 0. Multiplicities matter.
type state struct {
	next [129]uint16
	opts []int
}

func graph(rows []row) []state {
	states := make([]state, 1)
	ids := make(map[string]uint16)
	var insert func(string) uint16
	insert = func(w string) uint16 {
		if id := ids[w]; id != 0 {
			return id
		}
		require(len(states) < 65536, "multiset ID overflow")
		id := uint16(len(states))
		ids[w] = id
		states = append(states, state{})
		for i := 0; i < len(w); i++ {
			if i != 0 && w[i] == w[i-1] {
				continue
			}
			parent := insert(w[:i] + w[i+1:])
			x := int(w[i])
			require(states[parent].next[x] == 0, "duplicate transition")
			states[parent].next[x] = id
			states[parent].opts = append(states[parent].opts, x)
		}
		return id
	}
	require(insert("") == 1, "empty multiset")
	for _, w := range rows {
		insert(string(w[:]))
	}
	return states
}

type form struct {
	m, n int
	id   uint16
}

// All primitive pairs up to a simultaneous sign change.
func directions() []form {
	var out []form
	for m := range 256 {
		for n := range 256 {
			if (m|n)&1 != 0 && (256*m+n < 256*((-m)&255)+((-n)&255)) {
				out = append(out, form{m, n, 1})
			}
		}
	}
	require(len(out) == 24576, "primitive directions")
	return out
}

// On the four common small coordinates, 81 sums must already be distinct.
func injective(p, q *[dim]int) bool {
	var seen [57][57]bool
	for i := range 81 {
		x, y, code := 28, 28, i
		for j := range 4 {
			digit := code%3 - 1
			x += digit * p[j]
			y += digit * q[j]
			code /= 3
		}
		if seen[x][y] {
			return false
		}
		seen[x][y] = true
	}
	return true
}

// P and Q are two primitive projections independent modulo 2. Traverse
// four common small coordinates, then the other six. Each part is sorted
// separately. A partial direction list is only an upper bound.
func search(states []state, target int, check81 bool, complete func([dim]int, [dim]int, []form)) (counts [dim + 1]int) {
	var p, q [dim]int
	var live [dim + 1][]form
	live[0] = directions()
	for i := 1; i <= dim; i++ {
		live[i] = make([]form, 0, len(live[0]))
	}
	var visit func(h int, u, v uint16)
	visit = func(h int, u, v uint16) {
		counts[h]++
		if h == dim {
			if complete != nil {
				complete(p, q, live[h])
			}
			return
		}
		for _, a := range states[u].opts {
			if (h < 4 && a > 7) || (4 <= h && h < 7 && a < 9) {
				continue
			}
			for _, b := range states[v].opts {
				if (h < 4 && b > 7) || (a == 0 && b == 0) {
					continue
				}
				for _, sign := range [2]int{1, -1} {
					if sign < 0 && (a == 0 || b == 0) {
						continue
					}
					c := sign * b
					if h != 0 && h != 4 && (a > p[h-1] || (a == p[h-1] && c >= q[h-1])) {
						continue
					}
					p[h], q[h] = a, c
					if check81 && h == 3 && !injective(&p, &q) {
						continue
					}
					out := live[h+1][:0]
					for _, f := range live[h] {
						x := abs(int(int8(f.m*a + f.n*c)))
						f.id = states[f.id].next[x]
						if f.id != 0 {
							out = append(out, f)
						}
					}
					if len(out) >= target {
						live[h+1] = out
						visit(h+1, states[u].next[a], states[v].next[b])
					}
				}
			}
		}
	}
	visit(0, 1, 1)
	return counts
}

// At the lower boundary, bypass the graph and check all 65536 residues,
// counting both signs. Test injectivity separately for each disjoint block.
func auditSix(p, q [dim]int, live []form) {
	for i := range dim {
		require((p[i] == 0) != (q[i] == 0), "overlap on the six-direction boundary")
	}
	for _, v := range [2][dim]int{p, q} {
		sums := []int{0}
		for _, x := range v {
			if x == 0 {
				continue
			}
			for _, s := range sums {
				sums = append(sums, s+x, s-x)
			}
		}
		slices.Sort(sums)
		require(len(sums) == 243 && len(slices.Compact(sums)) == 243, "boundary injectivity")
	}
	ok := make(map[[2]int]bool)
	for m := range 256 {
		for n := range 256 {
			norm := 0
			for i := range dim {
				r := (m*p[i] + n*q[i]) & 255
				norm += min(r, 256-r)
			}
			if norm > 0 && norm <= 127 {
				require(m == 0 || n == 0, "mixed boundary projection")
				ok[[2]int{m, n}] = true
			}
		}
	}
	require(len(ok) == 12 && len(live) == 6, "signed directions at the boundary")
	for _, f := range live {
		require(ok[[2]int{f.m, f.n}] && ok[[2]int{(-f.m) & 255, (-f.n) & 255}], "wrong surviving pair")
	}
}

// Six slopes are attainable. Two independent copies use disjoint inputs.
func witness() {
	ws := [3][5]int{{87, 27, 9, 3, 1}, {5, 81, 27, 9, 3}, {-29, -9, -3, -1, 85}}
	var seen [256]bool
	var decode [256][5]int
	for i := range 243 {
		values := [3]int{}
		var x [5]int
		code := i
		for j := range 5 {
			x[j] = code%3 - 1
			for t, w := range ws {
				values[t] += w[j] * x[j]
			}
			code /= 3
		}
		for j, m := range [3]int{1, 3, 85} {
			require(values[j] == int(int8(m*values[0])), "six-direction witness")
		}
		q := byte(values[0])
		require(!seen[q], "witness collision")
		seen[q] = true
		decode[q] = x
	}
	// Two positions suffice for a collision for this particular code.
	for _, m := range [3]int{1, 3, 85} {
		require(int(int8(-m))+int(int8(2*m)) == int(int8(-4*m))+int(int8(5*m)), "two-column projections")
	}
	for _, q := range []int{-1, 2, -4, 5} {
		require(seen[byte(q)], "missing point for two-column collision")
	}
	require(decode[255][2]+decode[2][2] != decode[252][2]+decode[5][2], "two-column truth")
}

// Signs maximize the absolute determinant and the sum of absolute minors
// over the entrywise box. Check the two vertex bounds independently.
func maxMinors() (int, int) {
	sign := func(mask, i int) int { return 1 - 2*((mask>>i)&1) }
	d3, sum2 := 0, 0
	for m := range 1 << 9 {
		v := 0
		for j := range 3 {
			a, b := (j+1)%3, (j+2)%3
			v += sign(m, j) * (sign(m, 3+a)*sign(m, 6+b) - sign(m, 3+b)*sign(m, 6+a))
		}
		d3 = max(d3, abs(v))
	}
	for m := range 1 << 14 {
		v := 0
		for j := range 7 {
			for i := range j {
				v += abs(sign(m, i)*sign(m, 7+j) - sign(m, j)*sign(m, 7+i))
			}
		}
		sum2 = max(sum2, v)
	}
	return d3, sum2
}

func nonlinear() {
	const distinct = 5 * 5 * 5 * 5 * 5 * 5 * 5 * 5 * 5 * 5
	require((distinct+511*511-1)/(511*511) == 38 && 38 > 1<<5, "six binary coordinates")
	d3, sum2 := maxMinors()
	require(d3 == 4 && sum2 == 24, "minor bounds")
	cofactor := max(d3*sum2, 2*7*7, 2*6)
	require(cofactor == 98 && cofactor+1 <= 127, "positive weights")
	require((256-115)*(256-115) > 3*holes, "three points")
	start := [4]int{0, 48, 96, 140}
	require(start[0] == 0 && start[3]+116 == 256, "cover endpoints")
	for i := 1; i < len(start); i++ {
		require((116-start[i]+start[i-1])*116 > holes, "connected cover")
	}
	fmt.Println("minor bounds", d3, sum2, "max cofactor bound", cofactor)
}

func main() {
	audit := flag.Bool("audit", false, "cross-check the truncations and the two boundary cases")
	flag.Parse()
	var rows []row
	for g := 1; g <= 128; g *= 2 {
		v := coefficientRows(g)
		if *audit {
			auditRows(g, v)
		}
		fmt.Printf("g=%d rows=%d\n", g, len(v))
		if g == 1 {
			rows = v
		} else {
			require(len(v) == 0, "non-primitive projection")
		}
	}
	var support [11]int
	for _, w := range rows {
		require(w[6] <= 7 && w[7] >= 9, "three large coordinates")
		support[dim-slices.IndexFunc(w[:], func(x byte) bool { return x != 0 })]++
	}
	require(len(rows) == 118, "slope count")
	fmt.Println("support 5..10", support[5:])
	states := graph(rows)
	fmt.Println("multisets", len(states)-1)
	counts := search(states, 7, true, nil)
	fmt.Println("seven directions by depth", counts)
	require(counts == [11]int{1, 112, 2858, 22306, 10477, 45490, 44958, 11677, 262, 0, 0}, "seven directions")
	if *audit {
		loose := search(states, 10, false, nil)
		fmt.Println("ten, omit 81-point test", loose)
		require(loose[dim] == 0, "ten directions without injectivity pruning")
		six := search(states, 6, true, auditSix)
		fmt.Println("six, disjoint 5+5 verified", six)
		require(six[dim] == 81, "six-direction boundary")
	}
	witness()
	nonlinear()
	fmt.Println("sharp directions=6, nonlinear obstruction K>=18, same histogram K>=36")
}
