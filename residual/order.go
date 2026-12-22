package residual

import (
	"cmp"
	"math"
	"slices"
)

// BySum orders row and column vertices by absolute row or column sum
// before attempting predecessor links. This cheap heuristic can recover
// nested levels under a permutation. Equal sums need not mean equal
// vectors, so every coordinate is still checked. The plan retains
// original coordinates for multiplication, recovery and serialization.
func BySum(a, b []float32, m, k, n int) (*Plan, error) {
	if err := validate(a, b, m, k, n); err != nil {
		return nil, err
	}
	rows := sumOrder(a, m, k, false)
	cols := sumOrder(b, n, k, true)
	return encode(a, b, m, k, n, rows, cols), nil
}

func sumOrder(x []float32, h, d int, cols bool) forest {
	sum := make([]float64, h)
	if cols {
		for i, u := range x {
			sum[i%h] += float64(u)
		}
	} else {
		for i := range h {
			for _, v := range x[i*d : (i+1)*d] {
				sum[i] += float64(v)
			}
		}
	}
	f := forest{parent: make([]int32, h), order: make([]uint32, h)}
	for i := range f.order {
		f.order[i] = uint32(i)
	}
	slices.SortFunc(f.order, func(x, y uint32) int {
		if order := cmp.Compare(math.Abs(sum[x]), math.Abs(sum[y])); order != 0 {
			return order
		}
		return cmp.Compare(x, y)
	})
	elem := func(i, t int) float32 {
		if cols {
			return x[t*h+i]
		}
		return x[i*d+t]
	}
	for j := 1; j < h; j++ {
		u, v := int(f.order[j-1]), int(f.order[j])
		link := int32(u + 1)
		nz, diff := 0, 0
		for t := range d {
			a, b := elem(v, t), elem(u, t)
			if a != 0 {
				nz++
			}
			if a == b {
				continue
			}
			diff++
			if !exact(a, b) {
				link = 0
				break
			}
		}
		if diff < nz {
			f.parent[v] = link
		}
	}
	return f
}
