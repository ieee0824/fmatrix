package rowtrie_test

import (
	"fmatrix/rowtrie"
	"fmt"
)

func ExampleCompile() {
	a := []int8{1, 1, 0, 1, 1, 1, 1, 1, 1, 1, 0, 1, 0, 0, 0}
	p, plan, err := rowtrie.Compile(a, 5, 3, rowtrie.Options{})
	if err != nil {
		panic(err)
	}
	work := make([]int64, p.WorkLen(1))
	out := make([]int64, 5)
	if err := p.Mul(out, []int64{2, 3, 7}, 1, work); err != nil {
		panic(err)
	}
	fmt.Println(out, plan.Additions)
	// Output: [5 12 12 9 0] 3
}
