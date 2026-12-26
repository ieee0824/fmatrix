package main

import "fmt"

// A connected simple graph with n+1 edges consists, after removal of
// pendant trees, of three internally disjoint paths between two poles
// (theta), or two simple cycles joined by a possibly empty path (bar).
// No centroid assumption or reduction in the number of tokens is used.
type bicycle struct {
	*problem
	// An arm excludes both poles. A ring attached at one pole excludes
	// that pole. A stem includes its last pole but not the second ring.
	arms, double, triple map[key][]arm
	rings, stems         map[key][]branch
}

type arm struct {
	// Scores are indexed by the potential difference between the
	// poles in the order 0,-1,+1,-2,+2,... . A missing potential is
	// infeasible, never zero. Within a row the index is target count.
	q   [][]int
	how string
}

func totalKeys(target key, size int, visit func(key)) {
	for red := max(0, size-target.blue); red <= min(size, target.red); red++ {
		visit(key{red, size - red})
	}
}

func splitKeys(k key, lo, hi int, visit func(key, key)) {
	for n := lo; n <= hi; n++ {
		totalKeys(k, n, func(x key) { visit(x, k.sub(x)) })
	}
}

// Compute the worst score of disjoint pieces, with the right piece's
// potential reference 'dh' units above the left piece's.
func combine(left, right []int, red, dh, limit int) []int {
	n := min(len(left)+len(right)-1, limit+1)
	z := make([]int, n)
	for i := range z {
		z[i] = -1 << 28
	}
	for j, v := range right {
		shift := v + dh*(j-red)
		for i, w := range left[:min(n-j, len(left))] {
			z[i+j] = max(z[i+j], w+shift)
		}
	}
	return z
}

func betterArm(a, b arm) bool {
	if len(a.q) > len(b.q) {
		return false
	}
	for j, row := range a.q {
		if !leq(row, b.q[j]) {
			return false
		}
	}
	return true
}

// A partial arm has two distinct poles outside it. Try each possible
// colour pair once for all heights and target counts. At height 0 allow
// all nonpoles to choose from {0,1}, or all from {-1,0}. At +1 give
// height 1 to the right pole and any gained blue nonpoles. At -1 give
// height -1 to the right pole and any lost red nonpoles. Such potentials
// extend over every exterior graph, even the complete one.
func (b *bicycle) possible(k key, x arm) bool {
	u := b.target.sub(k)
	for l := 0; l <= 1; l++ {
		for h := 0; h <= 1; h++ {
			if b.fits(u, x, l, h) {
				return true
			}
		}
	}
	return false
}

func (b *bicycle) fits(u key, x arm, l, h int) bool {
	red, blue := u.red-l-h, u.blue-(2-l-h)
	if red < 0 || blue < 0 {
		return false
	}
	n := u.size()
	for i := max(0, b.target.red-n); i < len(x.q[0]); i++ {
		j := b.target.red - i
		zero := max(min(j, blue), min(n-j, red))
		// The right pole contributes one target slot for +1 or
		// one nontarget slot for -1. Pay its fixed colour offset.
		pos := min(j, blue+1) - h
		neg := min(n-j, red+1) - (1 - h)
		if x.q[0][i]+zero > b.threshold || x.q[2][i]+pos > b.threshold || x.q[1][i]+neg > b.threshold {
			return false
		}
	}
	return true
}

func (b *bicycle) insert(bank map[key][]arm, k key, x arm) {
	if !b.possible(k, x) {
		b.cut++
		return
	}
	v := bank[k]
	for _, a := range v {
		if betterArm(a, x) {
			b.discarded++
			return
		}
	}
	keep := v[:0]
	for _, a := range v {
		if betterArm(x, a) {
			b.discarded++
			continue
		}
		keep = append(keep, a)
	}
	bank[k] = append(keep, x)
}

// Put the root of a new tree at the old terminal and add a new edge
// to the new terminal. The two poles have not been counted as roots.
func (b *bicycle) extendArm(k, left, right key, x arm, t branch) {
	b.tried++
	r := b.target.red
	rem := b.target.size() - k.size()
	radius := min(len(x.q)/2+1, rem-1)
	mid := make([][]int, min(len(x.q), 2*radius+3))
	for i := range mid {
		mid[i] = combine(x.q[i], t.f, right.red, height(i), r)
	}
	step := func(h int) []int {
		n := len(mid[0])
		var row []int
		for v := h - 1; v <= h+1; v++ {
			j := idx(v)
			if j >= len(mid) {
				continue
			}
			if row == nil {
				row = make([]int, n)
				copy(row, mid[j])
			} else {
				for a, y := range mid[j] {
					row[a] = max(row[a], y)
				}
			}
		}
		if row == nil {
			panic("arm height")
		}
		return row
	}
	how := x.how + t.how
	zero := step(0)
	// Close the two poles into the same vertex before using the
	// stronger tests for distinct terminals. At least two internal
	// vertices are needed for a simple cycle.
	if left.size() > 0 {
		b.keep(b.rings, k, branch{zero, how}, 1)
	}
	if !b.feasible(k, zero, 2) {
		b.cut++
		return
	}
	q := make([][]int, 2*radius+1)
	q[0] = zero
	for i := 1; i < len(q); i++ {
		q[i] = step(height(i))
	}
	b.insert(b.arms, k, arm{q, how})
}

// For arms in parallel the heights must agree, so the possible range
// is the intersection. After two arms a third path will still be added.
// After three arms there is no additional path limiting the height.
func (b *bicycle) parallel(k key, x, y arm, pair bool) {
	b.tried++
	dst := b.triple
	count := min(len(x.q), len(y.q))
	if pair {
		dst = b.double
		count = min(count, 2*(b.target.size()-k.size()-1)+1)
	}
	q := make([][]int, count)
	for j := range q {
		q[j] = combine(x.q[j], y.q[j], 0, 0, b.target.red)
		if j == 0 && !b.feasible(k, q[0], 2) {
			b.cut++
			return
		}
	}
	b.insert(dst, k, arm{q, x.how + "|" + y.how})
}

func (b *bicycle) theta() (string, int) {
	n, r := b.target.size(), b.target.red
	for size := 1; size <= n-3; size++ {
		totalKeys(b.target, size, func(k key) {
			// One of these may be the single direct edge. They cannot
			// both be direct, nor may the third arm be direct.
			splitKeys(k, 0, size/2, func(a, c key) {
				if a.size() == c.size() && a.red > c.red {
					return
				}
				for _, x := range b.arms[a] {
					for _, y := range b.arms[c] {
						b.parallel(k, x, y, true)
					}
				}
			})
		})
	}
	for size := 2; size <= n-2; size++ {
		var found string
		answer := -1
		totalKeys(b.target, size, func(k key) {
			if answer >= 0 {
				return
			}
			splitKeys(k, 1, size-1, func(a, c key) {
				for _, x := range b.double[a] {
					for _, y := range b.arms[c] {
						b.parallel(k, x, y, false)
					}
				}
			})
			if len(b.triple[k]) == 0 {
				return
			}
			both := b.target.sub(k)
			splitKeys(both, 1, both.size()-1, func(l, u key) {
				if answer >= 0 {
					return
				}
				for _, x := range b.triple[k] {
					for _, s := range b.blocks[l] {
						for _, t := range b.blocks[u] {
							b.tried++
							worst := 0
							for j, v := range x.q {
								poles := combine(s.f, t.f, u.red, height(j), r)
								for i := max(0, r-len(poles)+1); i < len(v); i++ {
									worst = max(worst, v[i]+poles[r-i])
								}
								if worst > b.threshold {
									break
								}
							}
							if worst <= b.threshold {
								answer = worst
								found = s.how + "|" + x.how + "|" + t.how
								return
							}
						}
					}
				}
			})
			delete(b.triple, k)
		})
		if answer >= 0 {
			return found, answer
		}
	}
	return "", -1
}

// A bar is one ring, at least one rooted tree on a connecting path,
// and a second ring. A single path vertex is a shared articulation.
// Every edge of the connecting path is a bridge.
func (b *bicycle) bar() (string, int) {
	n, r := b.target.size(), b.target.red
	for size := 3; size <= n-2; size++ {
		answer := -1
		found := ""
		totalKeys(b.target, size, func(k key) {
			if answer >= 0 {
				return
			}
			splitKeys(k, 2, size-1, func(u, v key) {
				for _, root := range b.blocks[v] {
					for _, x := range b.rings[u] {
						b.tried++
						b.keep(b.stems, k, branch{combine(x.f, root.f, 0, 0, r), x.how + "|" + root.how}, 0)
					}
					for _, x := range b.stems[u] {
						b.tried++
						f := make([]int, len(x.f))
						for i, val := range x.f {
							f[i] = val + abs(i-u.red)
						}
						b.keep(b.stems, k, branch{combine(f, root.f, 0, 0, r), x.how + root.how}, 0)
					}
				}
			})
			for _, x := range b.stems[k] {
				for _, y := range b.rings[b.target.sub(k)] {
					b.tried++
					cost := combine(x.f, y.f, 0, 0, r)[r]
					if cost <= b.threshold {
						answer = cost
						found = x.how + "|" + y.how
						return
					}
				}
			}
		})
		if answer >= 0 {
			return found, answer
		}
	}
	return "", -1
}

func (p *problem) twoCycles(kind string) (string, int) {
	n := p.target.size()
	b := bicycle{problem: p, arms: map[key][]arm{{}: {{[][]int{{0}, {0}, {0}}, ""}}},
		double: make(map[key][]arm), triple: make(map[key][]arm), rings: make(map[key][]branch), stems: make(map[key][]branch)}
	p.blocks = make(map[key][]branch)
	p.forests = map[key][]branch{{}: {{[]int{0}, ""}}}
	for s := 1; s <= n-3; s++ {
		totalKeys(p.target, s, func(k key) {
			p.prepare(k)
			splitKeys(k, 0, s-1, func(left, right key) {
				for _, x := range b.arms[left] {
					for _, t := range p.blocks[right] {
						b.extendArm(k, left, right, x, t)
					}
				}
			})
		})
	}
	switch kind {
	case "theta":
		return b.theta()
	case "bar":
		return b.bar()
	}
	panic("unknown two-cycle kernel")
}

func runBicycles(lo, hi, extra int) {
	for r := lo; r <= hi; r++ {
		blue := 2*r + extra
		if r < 2 || blue < r || r+blue > 64 {
			panic("invalid two-cycle dimensions")
		}
		for _, kind := range []string{"theta", "bar"} {
			p := problem{target: key{r, blue}, threshold: 2*r - 2}
			how, d := p.twoCycles(kind)
			if d < 0 {
				how = "-"
			}
			fmt.Printf("kind=%s r=%d n=%d threshold=%d feasible=%t steps=%d tries=%d rejected=%d dominated=%d %s\n",
				kind, r, r+blue, p.threshold, d >= 0, d, p.tried, p.cut, p.discarded, how)
		}
	}
}
