package main

import (
	"fmt"
	"slices"
)

// The competitor sees only the two physical matrices and the block
// length. In particular, it receives no generator labels or inverse.
type tableCounts struct {
	products, adds, writes   uint64
	divisions, remainders    uint64
	dots, nonzeros, residual uint64
	offsets, offsetDots      uint64
}

type group struct {
	row     []int64
	indices []int
}

// Exact signed keys. In the supported examples every normalized
// coefficient and every extracted offset is in [-64,64].
func groupRows(data []int64, n, width int) ([]group, error) {
	order, scratch := make([]int, n), make([]int, n)
	for i := range order {
		order[i] = i
	}
	for j := width - 1; j >= 0; j-- {
		var pos [129]int
		for _, i := range order {
			x := data[i*width+j]
			if x < -64 || x > 64 {
				return nil, fmt.Errorf("radix key %d out of range", x)
			}
			pos[x+64]++
		}
		total := 0
		for i, c := range pos {
			pos[i] = total
			total += c
		}
		for _, i := range order {
			x := data[i*width+j] + 64
			scratch[pos[x]] = i
			pos[x]++
		}
		order, scratch = scratch, order
	}
	var groups []group
	for lo := 0; lo < n; {
		i := order[lo]
		row := data[i*width : (i+1)*width]
		hi := lo + 1
		for hi < n {
			j := order[hi]
			if !slices.Equal(row, data[j*width:(j+1)*width]) {
				break
			}
			hi++
		}
		groups = append(groups, group{row, order[lo:hi]})
		lo = hi
	}
	return groups, nil
}

func primitive(a []int64, n, r, block int, columns bool, stats *tableCounts) ([]group, []int64, error) {
	v, scales := make([]int64, n*r), make([]int64, n)
	for i := range n {
		start, step := i*n+block*r, 1
		if columns {
			start, step = block*r*n+i, n
		}
		g := int64(0)
		for j := 0; j < r && g != 1; j++ {
			x := a[start+j*step]
			if x < 0 {
				x = -x
			}
			for x != 0 {
				g, x = x, g%x
				stats.remainders++
			}
		}
		if g == 0 || a[start] == 0 {
			return nil, nil, fmt.Errorf("dense input required")
		}
		if a[start] < 0 {
			g = -g
		}
		scales[i] = g
		for j := range r {
			x := a[start+j*step] / g
			stats.divisions++
			if !columns && x != 1 && x != -1 {
				return nil, nil, fmt.Errorf("left primitive is not a sign vector")
			}
			v[i*r+j] = x
		}
	}
	groups, err := groupRows(v, n, r)
	return groups, scales, err
}

// Only use a strict majority. Zero is always a valid fallback.
func majority(x []int64) int64 {
	var value int64
	count := 0
	for _, v := range x {
		if count == 0 {
			value = v
		}
		if value == v {
			count++
		} else {
			count--
		}
	}
	count = 0
	for _, v := range x {
		if value == v {
			count++
		}
	}
	if 2*count <= len(x) {
		return 0
	}
	return value
}

// Multiplications, additions and output updates are counted literally.
// The first contribution to each output cell is a store, even if later
// contributions cancel. GCD remainders and divisions are separate.
func tableProduct(a, b []int64, n, r int, center bool) ([]int64, tableCounts, error) {
	out, seen := make([]int64, n*n), make([]bool, n*n)
	var stats tableCounts
	put := func(i, j int, v int64) {
		p := i*n + j
		if seen[p] {
			out[p] += v
			stats.adds++
		} else {
			out[p], seen[p] = v, true
		}
		stats.writes++
	}
	var us, vs [][]int64
	for j := 0; j < n/r; j++ {
		left, x, err := primitive(a, n, r, j, false, &stats)
		if err != nil {
			return nil, stats, err
		}
		right, y, err := primitive(b, n, r, j, true, &stats)
		if err != nil {
			return nil, stats, err
		}
		column := make([]int64, len(left))
		var v []int64
		for _, h := range right {
			for i, g := range left {
				// The first sign is positive in every primitive.
				s := h.row[0]
				for k := 1; k < r; k++ {
					if g.row[k] < 0 {
						s -= h.row[k]
					} else {
						s += h.row[k]
					}
				}
				column[i] = s
				stats.dots++
				stats.adds += uint64(r - 1)
				if s != 0 {
					stats.nonzeros++
				}
			}
			var base int64
			if center {
				base = majority(column)
			}
			if base != 0 {
				if v == nil {
					v = make([]int64, n)
				}
				for _, l := range h.indices {
					v[l] = base * y[l]
					stats.products++
				}
			}
			for p, s := range column {
				if s == base {
					continue
				}
				if base != 0 {
					s -= base
					stats.adds++
				}
				stats.residual++
				for _, i := range left[p].indices {
					f := s * x[i]
					stats.products++
					for _, l := range h.indices {
						put(i, l, f*y[l])
						stats.products++
					}
				}
			}
		}
		if v != nil {
			us, vs = append(us, x), append(vs, v)
		}
	}

	// Each nonzero column majority contributes a factor of one outer
	// product for this block. Group equal rows on both thin factors.
	e := len(us)
	stats.offsets = uint64(e)
	if e > 0 {
		fold := func(cols [][]int64) ([]group, error) {
			data := make([]int64, n*e)
			for j, col := range cols {
				for i, a := range col {
					data[i*e+j] = a
				}
			}
			return groupRows(data, n, e)
		}
		left, err := fold(us)
		if err != nil {
			return nil, stats, err
		}
		right, err := fold(vs)
		if err != nil {
			return nil, stats, err
		}
		for _, g := range left {
			for _, h := range right {
				dot := g.row[0] * h.row[0]
				for j := 1; j < e; j++ {
					dot += g.row[j] * h.row[j]
				}
				stats.offsetDots++
				stats.products += uint64(e)
				stats.adds += uint64(e - 1)
				if dot != 0 {
					for _, i := range g.indices {
						for _, l := range h.indices {
							put(i, l, dot)
						}
					}
				}
			}
		}
	}
	return out, stats, nil
}
