package blockquant_test

import (
	"fmatrix/blockquant"
	"fmt"
)

func ExamplePartition() {
	const m, k = 8, 64
	w := make([]float32, m*k)
	for i := range w {
		if i%k < 32 {
			w[i] = 7
		} else {
			w[i] = 0.875
		}
	}
	p, err := blockquant.Partition(w, m, k, 16, 2, blockquant.MaxAbs)
	if err != nil {
		panic(err)
	}
	op, err := p.Pack()
	if err != nil {
		panic(err)
	}
	x := make([]int8, k)
	for i := range x {
		x[i] = 1
	}
	dst := make([]float32, m)
	if err := op.MulVec(dst, x); err != nil {
		panic(err)
	}
	fmt.Println(len(p.Segments), op.Bytes(), dst[0])
	// Output: 2 320 252
}
