package main

import (
	"encoding/csv"
	"fmt"
	"math/bits"
	"strconv"
)

// Unordered full binary trees with distinct labels. Requiring the
// least label in the left child removes only sibling swaps.
type node struct {
	mask int
	l, r *node
}

func trees(mask int) []*node {
	first := mask & -mask
	if mask == first {
		return []*node{{mask: mask}}
	}
	var out []*node
	for a := (mask - 1) & mask; a != 0; a = (a - 1) & mask {
		if a&first == 0 {
			continue
		}
		for _, l := range trees(a) {
			for _, r := range trees(mask ^ a) {
				out = append(out, &node{mask, l, r})
			}
		}
	}
	return out
}

func (t *node) String() string {
	if t.l == nil {
		return strconv.Itoa(bits.TrailingZeros(uint(t.mask)))
	}
	return "(" + t.l.String() + "," + t.r.String() + ")"
}

// Positive two-row columns are encoded as a pair of bits after
// subtracting one. A subtree has two distinct rows precisely when
// its support intersects the bit mask different.
type mini struct {
	a, x      [4]int
	different int
	products  int
}

func twoRows(a, x [4]int) mini {
	p := mini{a: a, x: x}
	for j, v := range a {
		if v == 1 || v == 2 {
			p.different |= 1 << j
		}
		if v != 0 && x[j] != 0 {
			p.products++
		}
	}
	return p
}

type price struct {
	sum                  [2]int
	active, adds, static int
	clade                bool
}

// keep induces the representative tree without changing any other
// split. duplicate is the mask of the two equal physical columns.
func (t *node) cost(p *mini, keep, duplicate int) price {
	if keep&t.mask == 0 {
		return price{}
	}
	if t.l == nil {
		j := bits.TrailingZeros(uint(t.mask))
		v, x := p.a[j], p.x[j]
		return price{sum: [2]int{(1 + (v & 1)) * x, (1 + (v >> 1)) * x}, active: t.mask}
	}
	l, r := t.l.cost(p, keep, duplicate), t.r.cost(p, keep, duplicate)
	if l.active == 0 {
		return r
	}
	if r.active == 0 {
		return l
	}
	c := price{active: l.active | r.active, adds: l.adds + r.adds, static: l.static + r.static}
	c.clade = l.clade || r.clade || t.mask == duplicate
	for row := range c.sum {
		c.sum[row] = l.sum[row] + r.sum[row]
		if row == 0 || c.active&p.different != 0 {
			c.static++
			if l.sum[row] != 0 && r.sum[row] != 0 {
				c.adds++
			}
		}
	}
	return c
}

type histogram struct {
	delta           [4]int // index = folded minimum - raw minimum + 2
	cases, siblings int
}

func small(w *csv.Writer, witness bool) error {
	raw, folded := trees(15), trees(7)
	if len(raw) != 15 || len(folded) != 3 {
		return fmt.Errorf("incomplete tree enumeration")
	}
	if witness {
		if err := emit(w, "method", "tree", "products", "adds", "fold_adds", "operations", "row0", "row1"); err != nil {
			return err
		}
	}
	var h histogram
	choices := [4]int{-2, -1, 1, 2}
	for matrix := 0; matrix < 256; matrix++ {
		var a, b, pos, reps [4]int
		q, keep, duplicate := 0, 0, 0
		for j := range a {
			a[j] = (matrix >> (2 * j)) & 3
			p := 0
			for p < q && b[p] != a[j] {
				p++
			}
			if p == q {
				b[p], reps[p] = a[j], j
				keep |= 1 << j
				q++
			} else {
				duplicate = (1 << j) | (1 << reps[p])
			}
			pos[j] = p
		}
		if q != 3 || witness && a != [4]int{0, 2, 1, 0} {
			continue
		}
		for code := 0; code < 256; code++ {
			var x, y, projected [4]int
			var want [2]int
			for j := range x {
				x[j] = choices[(code>>(2*j))&3]
				y[pos[j]] += x[j]
				projected[reps[pos[j]]] += x[j]
				for i := range want {
					want[i] += x[j] * (1 + ((a[j] >> i) & 1))
				}
			}
			if y[0]*y[1]*y[2] == 0 || want[0]*want[1] == 0 || witness && x != [4]int{1, -1, -2, 2} {
				continue
			}
			orig, red, proj := twoRows(a, x), twoRows(b, y), twoRows(a, projected)
			minimum := [2]int{100, 100}
			for k, list := range [2][]*node{raw, folded} {
				p := &orig
				method := "raw"
				if k != 0 {
					p, method = &red, "folded"
				}
				for _, t := range list {
					v := t.cost(p, t.mask, duplicate)
					if v.sum != want {
						return fmt.Errorf("matrix %d input %d tree %s: incorrect result", matrix, code, t)
					}
					if k == 0 {
						u := t.cost(&proj, keep, duplicate)
						if u.sum != want || v.static < u.static+1 || orig.products < proj.products {
							return fmt.Errorf("induced static bound failed at %d/%d/%s", matrix, code, t)
						}
						if v.clade {
							h.siblings++
							if v.adds < u.adds+1 {
								return fmt.Errorf("sibling bound failed at %d/%d/%s", matrix, code, t)
							}
						}
					}
					total := p.products + v.adds + k
					if total < minimum[k] {
						minimum[k] = total
					}
					if witness {
						if err := emit(w, method, t, p.products, v.adds, k, total, v.sum[0], v.sum[1]); err != nil {
							return err
						}
					}
				}
			}
			d := minimum[1] - minimum[0]
			if d < -2 || d > 1 || witness && minimum != [2]int{6, 7} {
				return fmt.Errorf("unexpected optima %v at %d/%d", minimum, matrix, code)
			}
			h.delta[d+2]++
			h.cases++
		}
	}
	if witness {
		if h.cases != 1 {
			return fmt.Errorf("missing witness")
		}
		return nil
	}
	if h.cases != 24672 || h.siblings != 3*h.cases || h.delta != [4]int{6336, 10608, 6648, 1080} {
		return fmt.Errorf("unexpected all-tree histogram %+v", h)
	}
	if err := emit(w, "folded_minus_raw", "instances", "raw_trees", "folded_trees", "projected_checks", "sibling_checks"); err != nil {
		return err
	}
	for i, n := range h.delta {
		if err := emit(w, i-2, n, len(raw), len(folded), n*len(raw), n*len(folded)); err != nil {
			return err
		}
	}
	return nil
}
