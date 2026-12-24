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

func ExamplePanelPlan_Visit() {
	// A = [[1,2],[3,4],[5,6]], B = [[1,2,0],[0,1,3]].
	a, err := corner.Pack([]int32{1, 2, 3, 4, 5, 6}, 3, 2)
	if err != nil {
		panic(err)
	}
	b, err := corner.Pack([]int32{1, 2, 0, 0, 1, 3}, 2, 3)
	if err != nil {
		panic(err)
	}
	left, err := corner.PrepareLeftStream(a)
	if err != nil {
		panic(err)
	}
	right, err := corner.PrepareRightStream(b)
	if err != nil {
		panic(err)
	}
	rows, err := left.Split(2)
	if err != nil {
		panic(err)
	}
	cols, err := right.Split(2)
	if err != nil {
		panic(err)
	}
	p, err := corner.JoinPanels(rows, cols)
	if err != nil {
		panic(err)
	}
	ns, nw := p.WorkLen()
	slots := make([]corner.WordSlot, ns)
	words := make([]uint32, nw)
	sums := make([]int64, p.VisitLen())
	err = p.Visit(slots, words, sums, func(row, col int, values []int64) error {
		fmt.Println(row, col, values)
		return nil
	})
	if err != nil {
		panic(err)
	}
	// Output:
	// 0 0 [1 4]
	// 1 0 [3 10]
	// 0 2 [6]
	// 1 2 [12]
	// 2 0 [5 16]
	// 2 2 [18]
}
