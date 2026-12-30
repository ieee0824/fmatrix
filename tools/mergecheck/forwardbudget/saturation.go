package main

import (
	"fmt"
	"math/bits"
)

// Build the diagonal blocks, with a height-minimal binary tree above them.
// Before allocating, reject if A_(w+1)-2 is too large for this checker.
func saturated(degree, w int) (*tree, int, int64, error) {
	a, b := int64(1), int64(2)
	for i := 1; i <= w; i++ {
		a, b = b, 2*b+int64(degree-2)*a
		if b > maxLeaves+2 {
			return nil, 0, 0, fmt.Errorf("saturated d exceeds %d", maxLeaves)
		}
	}
	d := int(b) - 2
	cost := int64(d-w) * extra(degree) / int64(degree-1)
	var block func(int, int) *tree
	block = func(x, y int) *tree {
		if x == 0 || y == 0 {
			return branch()
		}
		u := &tree{kids: make([]*tree, degree)}
		u.kids[0] = block(x-1, y)
		for i := 1; i+1 < degree; i++ {
			u.kids[i] = block(x-1, y-1)
		}
		u.kids[degree-1] = block(x, y-1)
		return u
	}
	var top func(int, int) *tree
	top = func(start, length int) *tree {
		if length == 1 {
			return block(start, w+1-start)
		}
		left := length / 2
		return branch(top(start, left), top(start+left, length-left))
	}
	return top(1, w), d, cost, nil
}

func showSaturation(degree, w int, printTree bool) error {
	u, d, fee, err := saturated(degree, w)
	if err != nil {
		return err
	}
	v := inspect(u)
	best := w + bits.Len(uint(w-1))
	if v.degree != degree || v.w != w || v.n != d || v.cost != fee || v.p != best {
		return fmt.Errorf("diagonal witness failed: %+v", v)
	}
	fmt.Printf("d=%d degree=%d extra=%d cover=%d\n", d, degree, fee, w)
	fmt.Printf("transpose_first_best_forward=%d transpose_first_worst_forward=%d\n", best, 2*w-1)
	fmt.Printf("forward_first_lower=%d forward_first_upper_exclusive=%d\n", w+1, w+2)
	if degree == 2 {
		fmt.Printf("binary_optimum=%d\n", w+1)
	}
	if printTree {
		fmt.Println(notation(u))
	}
	return nil
}
