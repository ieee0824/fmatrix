package main

// Right columns i, i+h, ..., i+7h share three observations. Lay out
// consecutive i together so each vector stores consecutive answers.
type octetPlan struct {
	m, k, h         int
	packed, scratch []float32
	good            []int32
}

func (r *rowData) octetsPlan(j int) *octetPlan {
	if r.k < 1 || r.k > octetLimit || r.n <= 0 || r.n%8 != 0 || r.m <= 0 {
		panic("octets shape")
	}
	h := r.n / 8
	p := &octetPlan{r.m, r.k, h, make([]float32, 3*h*r.k), make([]float32, 3*h), make([]int32, h)}
	for row := range r.k {
		for col := range h {
			var x [8]int
			for t := range x {
				x[t] = int(r.b[j][row*r.n+t*h+col])
			}
			for t, z := range octetEncode(x) {
				p.packed[(row*3+t)*h+col] = float32(z)
			}
		}
	}
	return p
}

func octetAt(dst, src []float32, i, h int) {
	z := [3]int{int(src[i]), int(src[h+i]), int(src[2*h+i])}
	for j, x := range octetExact(z) {
		dst[i+j*h] = float32(x)
	}
}
func octetRepair(dst, src []float32, h int, valid []int32) (n int) {
	for i := range h {
		if valid[i] != 0 {
			continue
		}
		n++
		octetAt(dst, src, i, h)
	}
	return
}
