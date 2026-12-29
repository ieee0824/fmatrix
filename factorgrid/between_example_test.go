package factorgrid_test

import (
	"fmatrix/factorgrid"
	"fmt"
)

func ExampleCompileBetween() {
	// Points are the rows, unordered pairs the columns. A point gives
	// its incident pairs weight 3 and all other pairs weight 1.
	p, err := factorgrid.CompileBetween(5, 1, 2, []int64{3, 1})
	if err != nil {
		panic(err)
	}
	// Pairs 01,02,12,03,13,23,04,14,24,34 (colex order).
	x := []int64{1, 2, 3, 4, 5, 6, 7, 8, 9, 10}
	y := make([]int64, p.Rows())
	work := make([]int64, p.WorkLen())
	if err := p.Mul(y, x, 1, work); err != nil {
		panic(err)
	}
	fmt.Println(y)
	// Output: [83 89 95 105 123]
}

func ExampleRecognizeLayers() {
	// Each row corresponds to one point. The columns have been
	// shuffled and the first column appears again with a new scale.
	a := []int64{
		1, 1, 3, 3, 1, 3, 1, 3, 1, 1, -2,
		3, 1, 1, 1, 3, 1, 3, 3, 1, 1, -6,
		1, 3, 3, 1, 1, 1, 3, 1, 3, 1, -2,
		1, 3, 1, 3, 3, 1, 1, 1, 1, 3, -2,
		3, 1, 1, 1, 1, 3, 1, 1, 3, 3, -6,
	}
	labels, err := factorgrid.RecognizeLayers(a, 5, 11)
	if err != nil {
		panic(err)
	}
	fmt.Println(labels.GroundSize(), labels.RowWeight(), labels.ColumnWeight(), labels.Profile())
	p, err := labels.CompileProfile([]int64{1, 0})
	if err != nil {
		panic(err)
	}
	y := make([]int64, p.Rows())
	x := make([]int64, p.Cols())
	for j := range x {
		x[j] = 1
	}
	if err := p.Mul(y, x, 1, make([]int64, p.WorkLen())); err != nil {
		panic(err)
	}
	fmt.Println(y)
	// Output:
	// 5 1 2 [3 1]
	// [4 2 4 4 2]
}
