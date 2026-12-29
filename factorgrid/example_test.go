package factorgrid_test

import (
	"fmatrix/factorgrid"
	"fmt"
)

func ExampleCompileShared() {
	a := []int64{
		1, 2, 2, 8,
		2, 1, 4, 4,
		2, 4, 1, 4,
		2, 1, 1, 1,
	}
	p, err := factorgrid.CompileShared(a, 4, 4)
	if err != nil {
		panic(err)
	}
	x, y := []int64{1, 2, 3, 4}, make([]int64, 4)
	work := make([]int64, p.WorkLen())
	if err := p.Mul(y, x, 1, work); err != nil {
		panic(err)
	}
	fmt.Println(p.Stats().Factors, y)
	if err := p.MulTranspose(y, x, 1, work); err != nil {
		panic(err)
	}
	fmt.Println(y)
	// Output:
	// 2 [43 32 29 11]
	// [19 20 17 32]
}

func ExampleCompileParity() {
	a := []int64{
		1, 2, 2, 2,
		1, 1, 2, 1,
		1, 2, 1, 1,
		2, 2, 2, 1,
	}
	p, err := factorgrid.CompileParity(a, 4, 4, factorgrid.Overlap)
	if err != nil {
		panic(err)
	}
	x := []int64{1, 2, 3, 4}
	if err := p.Mul(x, x, 1, make([]int64, p.WorkLen())); err != nil {
		panic(err)
	}
	fmt.Println(p.Base(), p.Stats().Additions, x)
	// Output:
	// 2 7 [19 13 12 16]
}
