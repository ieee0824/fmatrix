package proximity_test

import (
	"fmt"

	"fmatrix/proximity"
)

func ExampleCompactSparse() {
	// One row. Distances 1 and 2 form pairs within [0,1,3] and
	// [8,10]. The first three positions can only make one pair.
	p, err := proximity.CompactSparse([]int{0, 1, 3, 8, 10}, []int{5}, 12,
		proximity.Policy{Span: 12, Radius: 3, Group: 4})
	fmt.Println(p.ByRadius, err)
	// Output: [{5 1 1} {4 1 0} {3 0 3} {3 0 3}] <nil>
}
