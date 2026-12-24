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

func ExampleRunPlan_MulSweep() {
	const k = 24
	a, err := cyclic.NewRunLeft(k, []cyclic.Pattern{{
		Step: 3, Offset: -1, Runs: []cyclic.Run{
			{End: 3, Value: 2}, {End: 5, Value: -1}, {End: 8, Value: 4},
		},
	}})
	if err != nil {
		panic(err)
	}
	b, err := cyclic.NewRunRight(k, []cyclic.Pattern{{
		Step: 5, Offset: 2, Runs: []cyclic.Run{
			{End: 4, Value: 3}, {End: 7, Value: 1}, {End: 9, Value: 0}, {End: 12, Value: -2},
		},
	}})
	if err != nil {
		panic(err)
	}
	p, err := cyclic.PrepareRuns(a, b)
	if err != nil {
		panic(err)
	}
	out := make([]int64, 1)
	work := make([]cyclic.RunEvent, p.WorkLen())
	if err := p.MulSweep(out, work); err != nil {
		panic(err)
	}
	fmt.Println(out, len(work))
	// Output: [38] 12
}

func ExampleRunPlan_VisitAuto() {
	// A small 2 by 12 matrix and two columns with different periods.
	rows, err := cyclic.NewRunLeft(12, []cyclic.Pattern{
		{Step: 1, Runs: []cyclic.Run{{End: 2, Value: 1}, {End: 4, Value: -1}}},
		{Step: 1, Runs: []cyclic.Run{{End: 1, Value: 2}}},
	})
	if err != nil {
		panic(err)
	}
	cols, err := cyclic.NewRunRight(12, []cyclic.Pattern{
		{Step: -1, Runs: []cyclic.Run{{End: 1, Value: 3}, {End: 3, Value: 2}, {End: 4, Value: 0}}},
		{Step: 2, Runs: []cyclic.Run{{End: 1, Value: 1}, {End: 3, Value: 0}}},
	})
	if err != nil {
		panic(err)
	}
	p, err := cyclic.PrepareRuns(rows, cols)
	if err != nil {
		panic(err)
	}
	// A hard cap of 64 bytes for events, plus one output row.
	work := make([]cyclic.RunEvent, min(p.WorkLen(), 64/16))
	err = p.VisitAuto(make([]int64, 2), work, func(i int, row []int64) error {
		fmt.Println(i, row)
		return nil
	})
	if err != nil {
		panic(err)
	}
	// Output:
	// 0 [-3 0]
	// 1 [42 8]
}
