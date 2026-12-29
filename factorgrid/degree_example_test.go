package factorgrid_test

import (
	"fmt"
	"slices"

	"fmatrix/factorgrid"
)

func ExampleCompileDegrees() {
	// F(t) = 1 + choose(t,3) + choose(t,7), with t decreasing.
	p, err := factorgrid.CompileDegrees(18, 8, 8, []int64{65, 37, 21, 11, 5, 2, 1, 1, 1})
	if err != nil {
		panic(err)
	}
	fmt.Println(p.Rows(), p.Cols(), p.Passes())
	fmt.Println(p.Stats().Additions, p.WorkLen())
	x := make([]int64, p.Cols())
	for i := range x {
		x[i] = 1
	}
	y := make([]int64, p.Rows())
	if err := p.Mul(y, x, 1, make([]int64, p.WorkLen())); err != nil {
		panic(err)
	}
	// Row sum = choose(18,8) + choose(8,3)*choose(15,5) + 8*11.
	fmt.Println(slices.Min(y), slices.Max(y))
	// Output:
	// 43758 43758 [137]
	// 965389 33000
	// 212014 212014
}

func ExampleDegreePlan_WithWorkLimit() {
	// F(t) = 2^t-1. The five active degrees do not fit together.
	p, err := factorgrid.CompileDegrees(12, 5, 6, []int64{31, 15, 7, 3, 1, 0})
	if err != nil {
		panic(err)
	}
	a, err := p.Consecutive(910)
	if err != nil {
		panic(err)
	}
	b, err := p.WithWorkLimit(910)
	if err != nil {
		panic(err)
	}
	// 26 has bits 1,3,4 and 36 has bits 2,5.
	fmt.Println(a.Stats().Additions, len(a.Passes()))
	fmt.Println(b.Stats().Additions, b.WorkLen(), b.Passes())
	x, y := make([]int64, b.Cols()), make([]int64, b.Rows())
	for i := range x {
		x[i] = 1
	}
	if err = b.Mul(y, x, 1, make([]int64, b.WorkLen())); err != nil {
		panic(err)
	}
	fmt.Println(slices.Min(y), slices.Max(y))
	// Output:
	// 26907 3
	// 25339 910 [26 36]
	// 5397 5397
}
