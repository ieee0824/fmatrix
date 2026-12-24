package panel_test

import (
	"fmt"

	"fmatrix/panel"
)

func ExamplePlan_Mul() {
	a := []int8{
		1, 0, -2,
		0, 3, 1,
	}
	b := []int8{
		1, 2, 3, 4, 5,
		0, 1, 0, 1, 0,
		2, 2, 2, 2, 2,
	}
	p, err := panel.Prepare(a, 2, 3, panel.LocalBytes)
	if err != nil {
		panic(err)
	}
	s, err := p.Sizes(5)
	if err != nil {
		panic(err)
	}
	w := s.Make()
	dst := make([]int32, 2*5)
	if err := p.Mul(dst, b, 5, w); err != nil {
		panic(err)
	}
	fmt.Println(dst[:5])
	fmt.Println(dst[5:])
	// Output:
	// [-3 -2 -1 0 1]
	// [2 5 2 5 2]
}
