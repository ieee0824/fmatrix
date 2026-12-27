// Independent search over all earlier contiguous parents and all
// minimal positive segmentations. No choice of missing column is assumed.
package main

import (
	"flag"
	"fmt"
	"math/bits"
)

func masks(n, a int) []int {
	var v []int
	for z := range 1 << n {
		if bits.OnesCount(uint(z)) == a {
			v = append(v, z)
		}
	}
	return v
}

// A translation is encoded by its two masks. In signed mode, x+y
// replaces x-y. Bitwise XOR alone cannot tell the signs.
type arc struct{ from, count, code int }
type segmentation struct {
	rows     []int
	possible [][]arc
	count    int
	labels   int
}

// A parent may read in either direction if reverse is set. It may be
// subtracted from a common constant if subtract is set. Find the exact
// minimum number of intervals after the seed by a suffix DP. Retain all
// optimal transitions when requested. The low n bits are the negative
// mask or the doubled part of a sum. The next n bits are the positive
// mask or the single part of a sum. The last bit distinguishes the two.
func allCuts(m []int, n int, reverse, subtract, keep bool) segmentation {
	r := segmentation{rows: m, possible: make([][]arc, len(m))}
	opt := make([]int, len(m)+1)
	dict := make(map[int]int)
	for t := len(m) - 1; t >= 1; t-- {
		opt[t] = len(m)
		for s := 0; s < t; s++ {
			for dir := 1; dir >= -1; dir -= 2 {
				if dir < 0 && !reverse {
					continue
				}
				for minus := 0; minus <= 1; minus++ {
					if minus != 0 && !subtract {
						continue
					}
					u := m[t] ^ m[s]
					fixed := u
					if minus != 0 {
						fixed = ^u
					}
					for L := 1; t+L <= len(m); L++ {
						k := s + dir*(L-1)
						if k < 0 || k >= t {
							break
						}
						x, y := m[t+L-1], m[k]
						if x^y != u || (x^m[t])&fixed != 0 {
							break
						}
						z := 1 + opt[t+L]
						if z > opt[t] {
							continue
						}
						if z < opt[t] {
							opt[t] = z
							r.possible[t] = r.possible[t][:0]
						}
						if keep {
							plus, negative := m[t]&u, m[s]&u
							code := plus<<n | negative
							if minus != 0 {
								code = 1<<(2*n) | u<<n | (m[t] & m[s])
							}
							if _, ok := dict[code]; !ok {
								dict[code] = len(dict)
							}
							r.possible[t] = append(r.possible[t], arc{s, L, dict[code]})
						}
					}
				}
			}
		}
	}
	r.count = opt[1]
	r.labels = len(dict)
	return r
}

func (r segmentation) minimum(n, a, budget, h int) (int, int64) {
	// A new maximum needs a new difference. Before the first a+1
	// outputs have been assigned, each remaining single hole in that
	// prefix also needs its own new difference.
	need := make([]int, len(r.rows))
	for t := 1; t < len(need); t++ {
		need[t] = n - bits.Len(uint(r.rows[t-1]))
		if t <= a {
			need[t] = n - t
		}
	}
	seen := make([]bool, r.labels)
	layers := make([]byte, len(r.rows))
	best := n * n
	var nodes int64
	var search func(int, int, int)
	search = func(t, types, deep int) {
		nodes++
		if t == len(r.rows) {
			best = min(best, deep)
			return
		}
		if deep >= best || types+need[t] > budget {
			return
		}
		for _, c := range r.possible[t] {
			if bits.OnesCount(uint(r.rows[t]^r.rows[c.from])) > 2*h {
				continue
			}
			known := seen[c.code]
			used := types
			if !known {
				if types >= budget {
					continue
				}
				used++
				seen[c.code] = true
			}
			d := deep
			for i := range c.count {
				y := layers[c.from+i] + 1
				layers[t+i] = y
				d = max(d, int(y))
			}
			search(t+c.count, used, d)
			seen[c.code] = known
		}
	}
	search(1, 0, 0)
	return best, nodes
}

func broom(a, q int) int {
	x := min(a, q)
	return x*(x+1)/2 + (q-x)*x
}

func gapJump(a, q int) int {
	d := broom(a, q)
	for t := 2; t <= min(a, q-1); t++ {
		tall := 0
		for k := t; k <= min(q, a+1); k++ {
			tall = max(tall, broom(a, k)-(k-t)*(t-1)+(q-k)*(k-1))
		}
		d = min(d, tall)
	}
	return d
}

func shortJump(a, q int) int {
	return min(gapJump(a, q), broom(a, q)-min(q/2, max(0, q-a+1)))
}

// Every minimum signed partition is checked for common cuts. If they
// coincide, each possible constant covers a set of whole runs. Find a
// smallest set of constants by unrestricted bit-mask set cover.
func (r segmentation) signedBudget(n, a int) int {
	mask := make([]uint32, r.labels)
	run := 0
	for i := 1; i < len(r.rows); {
		l := r.possible[i][0].count
		for _, c := range r.possible[i] {
			if c.count != l {
				panic(fmt.Sprintf("different signed cuts n=%d a=%d i=%d lengths=%d,%d", n, a, i, l, c.count))
			}
			mask[c.code] |= 1 << run
		}
		i += l
		run++
	}
	if run != r.count || run > 31 {
		panic("mask width")
	}
	on := make([]map[uint32]bool, run)
	for i := range on {
		on[i] = map[uint32]bool{}
	}
	for _, x := range mask {
		for y := x; y != 0; y &= y - 1 {
			on[bits.TrailingZeros32(y)][x] = true
		}
	}
	cache := map[uint32]int{0: 0}
	var cover func(uint32) int
	cover = func(left uint32) int {
		if z, ok := cache[left]; ok {
			return z
		}
		z := run + 1
		for r := range on[bits.TrailingZeros32(left)] {
			z = min(z, 1+cover(left&^r))
		}
		cache[left] = z
		return z
	}
	return cover(1<<run - 1)
}

func maxBits(a, q, h int) int {
	d := shortJump(a, q)
	if h == 1 {
		return d
	}
	for t := 1; t < q; t++ {
		save := 0
		for j := range min(a, h) {
			save += max(t+1-j, 0)
		}
		d = min(d, broom(a, q)-min(save-1, max(0, q-max(t, a-1))))
	}
	return d
}

func scan(n, a, depthN int) {
	q := n - a
	m := masks(n, a)
	p := allCuts(m, n, false, false, n <= depthN && a >= 3)
	r := allCuts(m, n, true, false, false)
	s := allCuts(m, n, false, true, false)
	z := allCuts(m, n, true, true, n <= depthN)
	d := min(a, q)
	if p.count != a*q || r.count != p.count || s.count != p.count || z.count != p.count-d*(d-1)/2 {
		panic(fmt.Sprintf("n=%d a=%d interval counts %d %d %d %d", n, a, p.count, r.count, s.count, z.count))
	}
	neg := reverseOnly(m)
	if want := reversePrediction(a, q); want != neg {
		panic(fmt.Sprintf("negative n=%d a=%d have %d want %d", n, a, neg, want))
	}
	if n > depthN {
		return
	}
	labels := z.signedBudget(n, a)
	wantLabels := n - 1 + d - 1
	if q == a && a >= 2 {
		wantLabels--
	}
	if labels != wantLabels {
		panic(fmt.Sprintf("n=%d a=%d signed constants=%d want=%d", n, a, labels, wantLabels))
	}
	if a < 3 {
		return
	}
	for h := 1; h <= min(a, q); h++ {
		for budget := n - 1; budget <= n; budget++ {
			want := broom(a, q)
			if budget == n {
				want = maxBits(a, q, h)
			}
			exact, visits := p.minimum(n, a, budget, h)
			if exact != want {
				panic(fmt.Sprintf("n=%d a=%d h=%d budget=%d exact=%d predicted=%d", n, a, h, budget, exact, want))
			}
			fmt.Printf("%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d\n", n, a, len(m), p.count, z.count, budget, h, exact, want, visits, gapJump(a, q), labels, neg)
		}
	}
}

func main() {
	end := flag.Int("intervals", 14, "largest n in the interval-count DP")
	full := flag.Int("depth", 11, "largest n in the parent and cut search")
	minN := flag.Int("first", 2, "smallest n")
	flag.Parse()
	if *end > 14 || *full > 11 || *full > *end || *minN < 2 || *minN > *end {
		panic("expected 2 <= first <= intervals <= 14, depth <= min(11,intervals)")
	}
	fmt.Println("n,a,rows,positive,mirrored,differences,exchanges,depth,prediction,states,gap_depth_with_n,mirrored_constants,reverse_only")
	for n := *minN; n <= *end; n++ {
		for a := 1; a < n; a++ {
			scan(n, a, *full)
		}
	}
}
