package lookup_test

import (
	"fmt"

	"fmatrix/lowbit/lookup"
)

func ExamplePack() {
	a := []int8{
		-3, -3, 2, -1,
		0, 2, 0, -2,
	}
	plan, err := lookup.Pack(a, 2, 4, 4, lookup.Options{
		Method: lookup.SparseDual, Group: 4, MaxTableBytes: 16 << 10,
	})
	if err != nil {
		panic(err)
	}
	work := make([]uint32, plan.WorkLen())
	dst := make([]int32, 2*4)
	x := []int8{
		1, 0, 0, 0,
		0, 1, 0, 0,
		0, 0, 1, 0,
		0, 0, 0, 1,
	}
	if err := plan.Mul(dst, x, 4, work); err != nil {
		panic(err)
	}
	fmt.Println(dst)
	x = []int8{1, 2, 3, 4, 5, 6, 7, 8}
	if err := plan.Mul(dst[:4], x, 2, work); err != nil {
		panic(err)
	}
	fmt.Println(dst[:4])
	// Output:
	// [-3 -3 2 -1 0 2 0 -2]
	// [-9 -14 -8 -8]
}
