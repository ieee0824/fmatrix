package lowbit_test

import (
	"fmatrix/lowbit"
	"fmt"
)

func ExampleLeft_Mul() {
	a, err := lowbit.PackLeft([]int8{2, -3, 7, -8, 0, 5}, 2, 3, 4)
	if err != nil {
		panic(err)
	}
	b, err := lowbit.PackRight([]int8{4, 1, -2, 2, 3, 3}, 3, 2, 4)
	if err != nil {
		panic(err)
	}
	c := make([]int32, 4)
	if err := a.Mul(c, b); err != nil {
		panic(err)
	}
	fmt.Println(c)
	// Output: [35 17 -17 7]
}
