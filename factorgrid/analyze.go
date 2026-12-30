package factorgrid

import (
	"cmp"
	"slices"
)

// Axis gives the output and input dimensions of one irreducible
// rectangular factor in the quotient by proportional rows/columns.
type Axis struct{ Rows, Cols int }

// Layout labels the physical indices. Equal labels mean proportional
// vectors. Row and Col are mixed-radix integers with the last axis
// varying fastest. Physical index zero has label zero on both sides.
// The core has exactly Height distinct rows and Width distinct columns.
type Layout struct {
	Height, Width int
	Axes          []Axis
	Row, Col      []int
}

// Compare (b-a)/(a*(2b-1)) in descending order for a by b factors.
// This minimizes adds plus multiplies when every scalar is charged.
func earlier(x, y Axis) int {
	s, t := int64(x.Cols-x.Rows), int64(y.Cols-y.Rows)
	if (s < 0) != (t < 0) {
		return cmp.Compare(t, s)
	}
	a := product(abs(s), uint64(y.Rows), 2*uint64(y.Cols)-1, 1)
	b := product(abs(t), uint64(x.Rows), 2*uint64(x.Cols)-1, 1)
	for i := 3; i >= 0; i-- {
		if a[i] == b[i] {
			continue
		}
		c := cmp.Compare(b[i], a[i])
		if s < 0 {
			return -c
		}
		return c
	}
	return 0
}

func (d coordinates) pack(index, order []int) []int {
	out := make([]int, len(d.code))
	parts, units := make([]int, len(order)), make([]int, len(order))
	for y, word := range d.code {
		clear(parts)
		for i := range units {
			units[i] = 1
		}
		for i, b := range d.radix {
			j := index[i]
			parts[j] += word % b * units[j]
			units[j] *= b
			word /= b
		}
		for _, j := range order {
			out[y] = out[y]*units[j] + parts[j]
		}
	}
	return out
}

// Analyze accepts a nonempty row-major m by n matrix. The magnitudes
// must be positive. Signs must factor as a row sign times a column sign.
// Time O(m*n) fixed-width word operations, working space O(m+n) words.
func Analyze(a []int64, m, n int) (Layout, error) {
	v, err := source(a, m, n)
	if err != nil {
		return Layout{}, err
	}
	col, row := v.coordinates(), v.transpose().coordinates()
	return v.connect(row, col), nil
}

// Connect isolated changes with nonunit cross ratio. Each edge joins
// digits that must belong to the same factor in any exact product.
func (v view) connect(row, col coordinates) Layout {
	h := len(row.radix)
	roots := make([]int, h+len(col.radix))
	for j := range roots {
		roots[j] = j
	}
	join := func(i, j int) {
		a, b := roots[i], roots[j]
		if a == b {
			return
		}
		for k, r := range roots {
			if r == b {
				roots[k] = a
			}
		}
	}
	rowStep := 1
	for i, r := range row.radix {
		colStep := 1
		for j, c := range col.radix {
			if roots[i] != roots[h+j] {
			test:
				for x := 1; x < r; x++ {
					u := row.rep[x*rowStep]
					base := v.ratio(u, 0)
					for y := 1; y < c; y++ {
						if v.ratio(u, col.rep[y*colStep]).cmp(base) != 0 {
							join(i, h+j)
							break test
						}
					}
				}
			}
			colStep *= c
		}
		rowStep *= r
	}
	// The two sides are quotients, so no isolated digit can remain.
	parts := make([]int, len(roots))
	index := make([]int, len(roots))
	var axes []Axis
	for i, r := range roots {
		if parts[r] == 0 {
			axes = append(axes, Axis{1, 1})
			parts[r] = len(axes)
		}
		p := parts[r] - 1
		index[i] = p
		if i < h {
			axes[p].Rows *= row.radix[i]
		} else {
			axes[p].Cols *= col.radix[i-h]
		}
	}
	order := make([]int, len(axes))
	for i, g := range axes {
		if min(g.Rows, g.Cols) < 2 {
			panic("isolated digit")
		}
		order[i] = i
	}
	slices.SortStableFunc(order, func(i, j int) int { return earlier(axes[i], axes[j]) })
	layout := Layout{Height: len(row.rep), Width: len(col.rep), Axes: make([]Axis, len(order)),
		Row: row.pack(index[:h], order), Col: col.pack(index[h:], order)}
	for i, j := range order {
		layout.Axes[i] = axes[j]
	}
	return layout
}
