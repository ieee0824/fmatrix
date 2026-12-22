package lowbit_test

import (
	"fmatrix/lowbit"
	"fmt"
)

func ExampleLeft_Mul() {
	a, err := lowbit.PackLeft([]int8{2, -3, 7, -8, 0, 5}, 2, 3, 4)
	if err != nil {
		panic(err)
	}
	b, err := lowbit.PackRight([]int8{4, 1, -2, 2, 3, 3}, 3, 2, 4)
	if err != nil {
		panic(err)
	}
	c := make([]int32, 4)
	if err := a.Mul(c, b); err != nil {
		panic(err)
	}
	fmt.Println(c)
	// Output: [35 17 -17 7]
}

func ExampleScaledLeft_Balance() {
	// The first four rows carry the high digits. Row 4 is the
	// partner of row 0. The final interval contains one value.
	q := []int8{
		2, -3, 7, 0, 0, 0, 0, 0, 0, 0, 0, 0,
		-7, 0, 5, 0, 0, 0, 0, 0, 0, 0, 0, 0,
	}
	l, err := lowbit.PackLeft(q, 8, 3, 4)
	if err != nil {
		panic(err)
	}
	s, err := l.WithScales(2, []float32{0.5, 1, 0, 0, 0, 0, 0, 0, 1, 0.5, 0, 0, 0, 0, 0, 0})
	if err != nil {
		panic(err)
	}
	b, err := s.Balance()
	if err != nil {
		panic(err)
	}
	out := make([]float32, 8)
	if err := b.MulVec(out, []int8{4, -2, 3}, nil, nil); err != nil {
		panic(err)
	}
	fmt.Println(out)
	// Output: [28 0 0 0 -20.5 0 0 0]
}
