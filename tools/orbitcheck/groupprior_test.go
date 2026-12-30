package main

import (
	"math/bits"
	"testing"
)

// This file deliberately has no dependency on orbit's evaluators. Enumerate
// the actual row groups, including isolated vertices, as restricted growth words.
func priorParts(m, limit int, visit func([]int, int)) {
	id := make([]int, m)
	var put func(int, int)
	put = func(i, k int) {
		if i == m {
			visit(id, k)
			return
		}
		for b := 0; b <= k && b < limit; b++ {
			id[i] = b
			if b == k {
				put(i+1, k+1)
			} else {
				put(i+1, k)
			}
		}
	}
	put(0, 0)
}

func priorMin(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// Independently minimize the shift over its five possible values.
// Each set of three vertices is a column represented by its bit mask.
func priorPrice(id []int, k, u, v, sign int) int {
	var hist [7][5]int
	for i, b := range id {
		z := ((v >> i) & 1) - sign*((u>>i)&1)
		hist[b][z+2]++
	}
	w := len(id)
	for b := 0; b < k; b++ {
		best := hist[b][2]
		for _, c := range hist[b] {
			if c-1 > best {
				best = c - 1
			}
		}
		w -= best
	}
	if u != 0 {
		return 2*w + 1
	}
	return 2 * w
}

// Force one real-to-real edge, contract it, then complete the tree by Prim.
// Minimizing over all forced edges tests every nonstar alternative.
func priorTrees(m int, triples []int) (int, int) {
	const inf = 1 << 28
	star, other := inf, inf
	n := len(triples)
	priorParts(m, m, func(id []int, k int) {
		var root [7]int
		var w [7][7]int
		cost := 0
		for j, v := range triples {
			root[j] = priorPrice(id, k, 0, v, 1)
			cost += root[j]
			for i, u := range triples[:j] {
				x := priorMin(priorPrice(id, k, u, v, 1), priorPrice(id, k, u, v, -1))
				w[i][j], w[j][i] = x, x
			}
		}
		star = priorMin(star, cost)
		for b := 1; b < n; b++ {
			for a := 0; a < b; a++ {
				d := root
				d[a] = priorMin(d[a], d[b])
				d[b] = inf
				used := 1 << b
				p := w[a][b]
				for step := 0; step < n-1; step++ {
					j := -1
					for i := 0; i < n; i++ {
						if used>>i&1 == 0 && (j == -1 || d[i] < d[j]) {
							j = i
						}
					}
					p += d[j]
					used |= 1 << j
					for i := 0; i < n; i++ {
						x := w[j][i]
						if i == a {
							x = priorMin(x, w[j][b])
						}
						if j == a {
							x = priorMin(x, w[b][i])
						}
						d[i] = priorMin(d[i], x)
					}
				}
				other = priorMin(other, p)
			}
		}
	})
	return star, other
}

func priorPacking(mask int, triples []int) int {
	if mask == 0 {
		return 0
	}
	x := mask & -mask
	best := priorPacking(mask^x, triples)
	for _, e := range triples {
		if e&x == 0 {
			continue
		}
		for s := e & mask; s != 0; s = (s - 1) & e & mask {
			if s&x == 0 || s == x {
				continue
			}
			p := bits.OnesCount(uint(s)) - 1 + priorPacking(mask^s, triples)
			if p > best {
				best = p
			}
		}
	}
	return best
}

func TestGroupPriorBinary(t *testing.T) {
	total := 0
	for m := 3; m <= 6; m++ {
		var extend func(int, []int)
		extend = func(start int, triples []int) {
		next:
			for e := start; e < 1<<m; e++ {
				if bits.OnesCount(uint(e)) != 3 {
					continue
				}
				for _, s := range triples {
					if bits.OnesCount(uint(s&e)) > 1 {
						continue next
					}
				}
				ee := append(triples, e)
				star, other := priorTrees(m, ee)
				want := 2 * (3*len(ee) - priorPacking((1<<m)-1, ee))
				if star != want || other <= star {
					t.Fatalf("m=%d columns=%v star=%d other=%d want=%d", m, ee, star, other, want)
				}
				total++
				extend(e+1, ee)
			}
		}
		extend(1, nil)
	}
	if total != 300 {
		t.Fatal(total)
	}
	star, other := priorTrees(7, []int{7, 25, 42, 52, 76})
	if star != 22 || other != 23 {
		t.Fatalf("gap example: %d %d", star, other)
	}
}

func TestGroupPriorTwo(t *testing.T) {
	var hist [2][121]int
	f := func(x int) int {
		if x < 15 {
			return 0
		}
		return x
	}
	for i := 0; i < 61; i++ {
		for j := 0; j < 61; j++ {
			hist[0][f(i)-f(j)+60]++
			hist[1][f(i)+f(j)]++
		}
	}
	for op, want := range []int{271, 225} {
		got := 0
		for _, count := range hist[op] {
			if count > got {
				got = count
			}
		}
		if got != want {
			t.Fatal(op, got)
		}
	}

	// On the last 2p rows optimize the 2q coordinates independently.
	// Compare with the norm using only q sign choices.
	total := 0
	for p := 1; p <= 3; p++ {
		for q := 1; q <= 3; q++ {
			for x := 0; x < 1<<(p*q); x++ {
				h, best := 0, 0
				for y := 0; y < 1<<q; y++ {
					sum := 0
					for i := 0; i < p; i++ {
						z := q - 2*bits.OnesCount(uint((x>>(i*q)^y)&((1<<q)-1)))
						if z < 0 {
							z = -z
						}
						sum += z
					}
					if sum > h {
						h = sum
					}
				}
				for y := 0; y < 1<<(2*q); y++ {
					sum := 0
					for i := 0; i < p; i++ {
						for flip := 0; flip < 2; flip++ {
							hits := 0
							for j := 0; j < 2*q; j++ {
								if (x>>(i*q+j/2)^flip^y>>j)&1 == 0 {
									hits++
								}
							}
							if hits < q {
								hits = q
							}
							sum += hits
						}
					}
					if sum > best {
						best = sum
					}
				}
				if best != 2*p*q+h {
					t.Fatal(p, q, x, best, h)
				}
				total++
			}
		}
	}
	if total != 682 {
		t.Fatal(total)
	}
}
