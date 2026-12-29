package factorgrid_test

import (
	"fmatrix/factorgrid"
	"fmt"
)

func ExampleCompileProfileCube() {
	// Each pair plays once. At row {0,1}, the input is 1,
	// the total is 21 and the sum of the two point totals is 16.
	x := []int64{1, 2, 3, 4, 5, 6}
	p, err := factorgrid.CompileProfileCube(4, 2, 1)
	if err != nil {
		panic(err)
	}
	err = p.Visit(x, make([]int64, p.RowWorkLen()), func(label int, row []int64) {
		if label == 0 {
			fmt.Println(row)
		} // total+1, then add or subtract 16
	})
	if err != nil {
		panic(err)
	}
	// Output:
	// [22 38 6]
}

func ExampleCompileTernarySweep() {
	p, err := factorgrid.CompileTernarySweep(4, 2)
	if err != nil {
		panic(err)
	}
	// F(0), F(1), F(2) are the trits of 2 = -1+3.
	// Choose profile index 1 for 2. A disjoint pair contributes
	// negatively, a pair sharing one point positively.
	f, err := p.Profile(1)
	if err != nil {
		panic(err)
	}
	fmt.Println(f)
	x := []int64{1, 2, 3, 4, 5, 6}
	err = p.Visit(x, make([]int64, p.WorkLen()), func(i int, row []int64) {
		if i == 0 {
			fmt.Println(row[1])
		} // 2 + 3 + 4 + 5 - 6
	})
	if err != nil {
		panic(err)
	}
	// Output:
	// [-1 1 0]
	// 8
}
