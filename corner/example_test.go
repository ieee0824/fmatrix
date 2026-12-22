package corner_test

import (
	"fmt"

	"fmatrix/corner"
)

func ExamplePrepare() {
	// Each entry changes an entire bottom-right rectangle.
	a, err := corner.New(3, 3, []corner.Entry{
		{Row: 0, Col: 0, Value: 7}, {Row: 0, Col: 1, Value: 2}, {Row: 0, Col: 2, Value: 2},
		{Row: 1, Col: 0, Value: 2}, {Row: 1, Col: 1, Value: 2},
		{Row: 2, Col: 0, Value: 2}, {Row: 2, Col: 2, Value: 2},
	})
	if err != nil {
		panic(err)
	}
	plan, err := corner.Prepare(a, a)
	if err != nil {
		panic(err)
	}
	c := make([]int64, 9)
	if err = plan.Mul(c); err != nil {
		panic(err)
	}
	fmt.Println(c[:3])
	fmt.Println(c[3:6])
	fmt.Println(c[6:])
	// Output:
	// [251 345 421]
	// [345 475 579]
	// [421 579 707]
}
