package factorgrid_test

import (
	"fmt"
	"math/bits"

	"fmatrix/factorgrid"
)

func ExampleRecognizeRadial() {
	// All pairs of five points, in unrelated row and column orders.
	labels := []uint{3, 5, 6, 9, 10, 12, 17, 18, 20, 24}
	w := []int64{7, 3, 11}
	a := make([]int64, 100)
	for i, u := range labels {
		for j := range labels {
			v := labels[(3*j+4)%10]
			a[i*10+j] = w[bits.OnesCount(u&^v)]
		}
	}
	s, err := factorgrid.RecognizeRadial(a, 10, 10)
	if err != nil {
		panic(err)
	}
	fmt.Println(s.GroundSize(), s.Weight(), s.Profile())
	p, err := s.Compile(factorgrid.SubsetSums)
	if err != nil {
		panic(err)
	}
	q, err := s.CompileProfile([]int64{0, 1, -1}, factorgrid.SubsetSums)
	if err != nil {
		panic(err)
	}
	x, y := make([]int64, 10), make([]int64, 10)
	for i := range x {
		x[i] = 1
	}
	for _, plan := range []*factorgrid.Johnson{p, q} {
		if err := plan.Mul(y, x, 1, make([]int64, plan.WorkLen())); err != nil {
			panic(err)
		}
		fmt.Println(y[0])
	}
	// Output:
	// 5 2 [7 3 11]
	// 58
	// 3
}
