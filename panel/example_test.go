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

func ExampleLocalPairs() {
	// Both rows prefer the same pairing: (0,1) and (2,3).
	a := []int8{
		2, -3, 0, 0,
		0, 0, -1, 4,
	}
	b := []int8{
		1, 2, 3, 4,
		10, 0, 0, 2,
		0, 1, 2, 3,
		5, 4, 3, 2,
	}
	p, err := panel.Prepare(a, 2, 4, panel.LocalPairs)
	if err != nil {
		panic(err)
	}
	s := p.Storage()
	fmt.Println(s.Records, s.OrderBytes, s.Bytes)
	table := make([]uint32, p.TableLen())
	dst := make([]int32, 8)
	if err := p.Mul4(dst, b, table); err != nil {
		panic(err)
	}
	fmt.Println(dst[:4])
	fmt.Println(dst[4:])
	// Output:
	// 2 1 17
	// [-28 4 6 2]
	// [20 15 10 5]
}
