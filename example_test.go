package fmatrix_test

import (
	fm "fmatrix"
	"fmt"
)

// Reuse the same lossless representation of A for two right operands.
func ExampleDictionaryWorkspace_MulRow16() {
	const m, k, n = 8, 4, 2
	a := make([]float32, m*k)
	for i, s := range []float32{1, 2, -1, -2, .5, -.5, 4, -4} {
		for l, v := range []float32{0, 1, 2, 3} {
			a[i*k+l] = v * s
		}
	}
	rows, ok := fm.Compress(a, m, k, k).PackRow16()
	if !ok {
		panic("not representable as Row16")
	}
	fmt.Println(4*len(a), rows.Bytes())
	var work fm.DictionaryWorkspace
	c := make([]float32, m*n)
	work.MulRow16(c, rows, []float32{1, 0, 0, 1, 1, 0, 0, 1}, n)
	fmt.Println(c)
	work.MulRow16(c, rows, []float32{1, 1, 1, 1, 1, 1, 1, -1}, n)
	fmt.Println(c[:4])
	// Output:
	// 128 40
	// [2 4 4 8 -2 -4 -4 -8 1 2 -1 -2 8 16 -8 -16]
	// [6 0 12 0]
}

func ExamplePackScaledBytes() {
	// The original fractions would lose precision if cast directly to int8.
	a := []float32{.5, .125, 1, -.25}
	b := []float32{2, 1, 8, -4}
	pair, ok := fm.PackScaledBytes(a, b, 2, 2, 2)
	c := make([]float32, 4)
	if ok {
		pair.Mul(c)
	} else {
		fm.Mul(c, a, b, 2, 2, 2)
	}
	fmt.Println(ok, c)
	// Output:
	// true [2 0 0 2]
}

func ExampleDictionaryWorkspace_MulPatch16() {
	const m, k, n = 128, 64, 2
	a, b := make([]float32, m*k), make([]float32, k*n)
	for i := range m {
		for l := range k {
			a[i*k+l] = 2
		}
		a[i*k+i%k]++ // Each row has one correction.
	}
	for l := range k {
		b[l*n], b[l*n+1] = 1, float32(l)
	}
	p, ok := fm.Patch(a, m, k, k).PackPatch16(b, n)
	if !ok {
		panic("unsupported dictionary")
	}
	fmt.Println(p.Bytes() < 4*(len(a)+len(b)))
	a, b = nil, nil // The packed representation owns both inputs.
	c := make([]float32, m*n)
	var work fm.DictionaryWorkspace
	work.MulPatch16(c, p)
	fmt.Println(c[:4], c[len(c)-2:])
	// Output:
	// true
	// [129 4032 129 4033] [129 4095]
}
