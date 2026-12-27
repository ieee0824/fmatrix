// Count switches for every ordered one-column input through a chosen size.
// Each line is an explicit bit mask, unrelated to the production histograms.
package main

import (
	"flag"
	"fmt"
	"math/bits"
)

type lines struct {
	g    int
	mask []uint32
}

type option struct {
	score, err, b, axis int
}

func (z option) improves(v option) bool {
	if z.score != v.score {
		return z.score < v.score
	}
	if z.err != v.err {
		return z.err < v.err
	}
	if z.b != v.b {
		return z.b < v.b
	}
	return z.axis < v.axis
}

func (r lines) price(x uint32) (int, int) {
	var errors, ones, zeros int
	for _, mask := range r.mask {
		h := bits.OnesCount32(x & mask)
		errors += min(h, r.g-h)
		if h*2 > r.g {
			ones++
		}
		if h*2 < r.g {
			zeros++
		}
	}
	return min(ones, 1+zeros), errors
}

func grids(m int) [][]lines {
	var all [][]lines
	for b := 2; b < m; b++ {
		if m%b != 0 {
			continue
		}
		a := m / b
		i, j := lines{b, make([]uint32, a)}, lines{a, make([]uint32, b)}
		for t := range m {
			i.mask[t/b] |= 1 << t
			j.mask[t%b] |= 1 << t
		}
		all = append(all, []lines{i, j})
	}
	return all
}

func counts(m int) (int, int) {
	candidates := grids(m)
	if len(candidates) == 0 {
		return 0, 0
	}
	var switches, exact int
	for x := uint32(0); x < 1<<m; x++ {
		l, h := option{score: 1 << 30}, option{score: 1 << 30}
		for _, pair := range candidates {
			b := len(pair[1].mask)
			fixed := 4 + 9*(b+len(pair[0].mask))
			for axis, r := range pair {
				w, e := r.price(x)
				y := option{fixed + w + 3*e, e, b, axis}
				if y.improves(l) {
					l = y
				}
				y.score += 8 * e
				if y.improves(h) {
					h = y
				}
			}
		}
		l.score += 8 * l.err
		if l.score < h.score || l.err < h.err {
			panic("invalid envelope")
		}
		if l.score > h.score {
			if switches == 0 {
				fmt.Printf("first m=%d row0-first=%0*b reused=%v new=%v\n", m, m, bits.Reverse32(x)>>(32-m), l, h)
			}
			switches++
			if h.err == 0 {
				exact++
			}
		}
	}
	return switches, exact
}

func main() {
	n := flag.Int("max", 18, "last row length, up to 24")
	flag.Parse()
	if *n < 4 || *n > 24 {
		panic("expected 4..24")
	}
	fmt.Println("m inputs strict_switches to_zero")
	for m := 4; m <= *n; m++ {
		if len(grids(m)) == 0 {
			continue
		}
		n, z := counts(m)
		fmt.Println(m, 1<<m, n, z)
	}
}
