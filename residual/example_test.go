package residual_test

import (
	fm "fmatrix"
	"fmatrix/residual"
	"fmt"
)

func ExampleTryExact() {
	// Dense row-major matrices. Any ordinary dense product can be used
	// as the fallback. Only the accepted branch carries an exactness proof.
	const q = 64
	a, b, c := make([]float32, q*q), make([]float32, q*q), make([]float32, q*q)
	for i := range q {
		for t := range q {
			v := float32(1)
			if t <= i {
				v = 3
			}
			a[i*q+t], b[t*q+i] = v, v
		}
	}
	if p, ok := residual.TryExact(a, b, q, q, q); ok {
		p.Mul(c, make([]uint64, p.ScratchWords()))
		fmt.Println(p.Both(), p.Stats().Products)
	} else {
		fm.Mul(c, a, b, q, q, q)
	}
	fmt.Println(c[0], c[q*q-1])
	// Output:
	// true 253
	// 72 576
}

func ExamplePlan_Rows() {
	// A = [[1,0],[1,2],[1,2]], B = [[3,3,3],[0,5,4]].
	left := []residual.Change{{Vertex: 0, Axis: 0, Delta: 1}, {Vertex: 1, Axis: 1, Delta: 2}}
	right := []residual.Change{{Vertex: 0, Axis: 0, Delta: 3}, {Vertex: 1, Axis: 1, Delta: 5}, {Vertex: 2, Axis: 1, Delta: -1}}
	p, err := residual.FromChanges(3, 2, 3, left, right)
	if err != nil {
		panic(err)
	}
	fmt.Println(p.ProductGrid().Exact())
	r := p.Rows()
	fmt.Println(r.LiveRows(), r.BufferLen(), r.ScratchWords())
	r.Visit(make([]float32, r.BufferLen()), make([]uint64, r.ScratchWords()), func(i int, row []float32) bool {
		fmt.Println(i, row)
		return true
	})
	// Output:
	// true
	// 1 3 0
	// 0 [3 3 3]
	// 1 [3 13 11]
	// 2 [3 13 11]
}
