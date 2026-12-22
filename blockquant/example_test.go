package blockquant_test

import (
	"bytes"
	"fmatrix/blockquant"
	"fmatrix/lowbit"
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

func ExampleAnalysis_Within() {
	// Four intervals of length 16 would exactly represent all rows.
	// Request the fewest intervals at that same error.
	const m, k = 8, 64
	w := make([]float32, m*k)
	for i := range w {
		if i%k < 32 {
			w[i] = 7
		} else {
			w[i] = 0.875
		}
	}
	tab, err := blockquant.Analyze(w, m, k, 16, 4, blockquant.LeastSquares)
	if err != nil {
		panic(err)
	}
	p, err := tab.Within(0)
	if err != nil {
		panic(err)
	}
	op, err := p.Pack()
	if err != nil {
		panic(err)
	}

	// A reader needs only the record and the payload limit.
	var out bytes.Buffer
	n, err := op.WriteTo(&out)
	if err != nil {
		panic(err)
	}
	loaded, err := lowbit.ReadSegments(&out, 512)
	if err != nil {
		panic(err)
	}
	fmt.Println(len(p.Segments), p.SquaredError, loaded.Bytes(), n)
	// Output: 2 0 320 340
}
