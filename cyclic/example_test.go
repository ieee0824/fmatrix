package cyclic_test

import (
	"fmt"

	"fmatrix/cyclic"
)

func ExamplePrepare() {
	// One length-11 row, one length-11 column, different strides.
	a, err := cyclic.NewLeft(11, []cyclic.Pulse{
		{Step: 3, Offset: 1, Width: 4, Inside: 5, Outside: -2},
	})
	if err != nil {
		panic(err)
	}
	b, err := cyclic.NewRight(11, []cyclic.Pulse{
		{Step: 4, Offset: 2, Width: 5, Inside: 7, Outside: 1},
	})
	if err != nil {
		panic(err)
	}
	p, err := cyclic.Prepare(a, b)
	if err != nil {
		panic(err)
	}
	out := make([]int64, 1)
	if err := p.Mul(out); err != nil {
		panic(err)
	}
	fmt.Println(out)
	// Output: [30]
}

func ExamplePlan_Visit() {
	// A has period 2 in one row and 3 in the other. Reuse the
	// temporary bitmap for all four signals, then discard it.
	const k = 6
	scratch := make([]uint32, cyclic.BitmapLen(k))
	a, err := cyclic.PackLeftWithBitmap([]int32{
		1, 0, 1, 0, 1, 0,
		0, 2, 0, 0, 2, 0,
	}, 2, k, scratch)
	if err != nil {
		panic(err)
	}
	b, err := cyclic.PackRightWithBitmap([]int32{
		1, -2,
		0, 5,
		0, -2,
		1, 5,
		0, -2,
		0, 5,
	}, k, 2, scratch)
	if err != nil {
		panic(err)
	}
	p, err := cyclic.Prepare(a, b)
	if err != nil {
		panic(err)
	}
	err = p.Visit(make([]int64, 2), func(i int, row []int64) error {
		fmt.Println(i, row)
		return nil
	})
	if err != nil {
		panic(err)
	}
	// Output:
	// 0 [1 -6]
	// 1 [0 6]
}
