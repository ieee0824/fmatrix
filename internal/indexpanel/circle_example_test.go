//go:build !armprobe

package indexpanel_test

import (
	"fmt"

	"fmatrix/internal/indexpanel"
)

func ExamplePackFragments() {
	// The two left rows select 0..15 and 0,2,...,30 respectively.
	const m = 2
	cols := make([]byte, 16*m)
	for j := range 16 {
		cols[j] = byte(j)
		cols[16+j] = byte(2 * j)
	}
	plan, err := indexpanel.PackFragments(cols, m, 128, 16, 4)
	if err != nil {
		panic(err)
	}
	work := make([]uint32, plan.WorkLen4())
	dst := make([]int32, m*4)
	b := make([]int8, 128*4)
	for j := range 128 {
		b[4*j], b[4*j+1], b[4*j+2], b[4*j+3] = 1, int8(j), int8(j-64), -1
	}
	if err := plan.Mul4(dst, b, work); err != nil {
		panic(err)
	}
	fmt.Println(dst)
	// Reuse the same row codes and workspace with a changed right operand.
	b[0] = 0
	if err := plan.Mul4(dst, b, work); err != nil {
		panic(err)
	}
	fmt.Println(dst)
	// Output:
	// [16 120 -904 -16 16 240 -784 -16]
	// [15 120 -904 -16 15 240 -784 -16]
}
