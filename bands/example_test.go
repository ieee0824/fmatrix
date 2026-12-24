package bands_test

import (
	"fmt"

	"fmatrix/bands"
)

func ExamplePartition() {
	// Each pair of rows uses two columns. One map per pair costs
	// less here than one map for the whole matrix.
	a := []int8{
		1, 0, 3, 0,
		0, 0, 5, 0,
		0, 2, 0, 4,
		0, 0, 0, 7,
	}
	plan, cost, err := bands.Partition(a, 4, 4, bands.Cost{Width: 2, Open: 1, Gather: 2, Cell: 3})
	fmt.Println(plan, cost, err)
	// Output: [{2 1} {4 1}] 18 <nil>
}
