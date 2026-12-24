package main

import (
	"fmt"
	"math/rand/v2"

	"fmatrix/corner"
)

// Each row receives d marks on each of two passes. The second
// layout transposes the groups of inner positions, carrying the same
// coefficients with them. Both inputs are dense after integration.
func waves(q, d int, interleave bool) pair {
	if q%d != 0 {
		panic("incomplete group")
	}
	r := rand.New(rand.NewPCG(173, uint64(q)))
	group := q / d
	tag := "waves"
	if interleave {
		tag = "woven"
	}
	e := make([]corner.Entry, 0, 2*q*d)
	f := make([]corner.Entry, 0, 2*q*d)
	for i := range q {
		for pass := range 2 {
			for j := range d {
				t := i/d*d + j
				v := 4 + 4*r.IntN(2)
				if pass == 1 {
					v = 2 * (1 + r.IntN(3))
				} else if i == t {
					v = 2 + 4*r.IntN(2)
					if i == 0 {
						v = 1
					}
				}
				if interleave {
					t = group*j + i/d
				}
				u := int32(t + pass*q)
				e = append(e, corner.Entry{Row: int32(i), Col: u, Value: int64(v)})
				f = append(f, corner.Entry{Row: u, Col: int32(i), Value: int64(v)})
			}
		}
	}
	return fromMarks(fmt.Sprintf("%s-%d-%d", tag, q, d), q, 2*q, q, e, f)
}

// changeTree assigns each owner the nodes on one root-to-leaf path.
func changeTree(level int, interleave bool) pair {
	d := 1 << level
	q := d * d
	r := rand.New(rand.NewPCG(184, uint64(q)))
	tag := "tree"
	if interleave {
		tag = "zip"
	}
	e, f := make([]corner.Entry, 0, q*(2*d+1)), make([]corner.Entry, 0, q*(2*d+1))
	add := func(i, x, y, odd int) {
		e = append(e, corner.Entry{Row: int32(i), Col: int32(x), Value: int64(2 + 2*r.IntN(3) + odd)})
		f = append(f, corner.Entry{Row: int32(y), Col: int32(i), Value: int64(2 + 2*r.IntN(3) + odd)})
	}
	for i := range q {
		add(i, 0, 0, 0)
	}
	next := 1
	var visit func(int, int, int)
	visit = func(first, size, h int) {
		w := 1 << h
		for j := range w {
			x, y := next+j, next+w+j
			if interleave {
				x, y = next+2*j, next+2*j+1
			}
			for i := first; i < first+size; i++ {
				add(i, x, y, 0)
			}
		}
		next += 2 * w
		if h == level {
			for i := first; i < first+size; i++ {
				add(i, next, next, 1)
				next++
			}
			return
		}
		visit(first, size/2, h+1)
		visit(first+size/2, size/2, h+1)
	}
	visit(0, q, 0)
	return fromMarks(fmt.Sprintf("%s-%d", tag, q), q, next, q, e, f)
}

func structures(levels ...int) []pair {
	var out []pair
	for _, l := range levels {
		d := 1 << l
		for _, z := range []bool{false, true} {
			out = append(out, waves(d*d, d, z))
		}
		for _, z := range []bool{false, true} {
			out = append(out, changeTree(l, z))
		}
	}
	return out
}
