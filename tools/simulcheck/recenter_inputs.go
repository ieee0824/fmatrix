package main

// Use a signed population count for every reference dot. This oracle
// uses neither the five-trit tables nor any FP32 product. Small shapes
// and sampled long dots are also checked by direct integer loops.
func drawReProduct(c rectCase) *rowData {
	r := drawTritSource(c, prefixMax)
	m := r.supports()
	for j := range r.b {
		v := make([]int32, r.m*r.n)
		for i := range r.m {
			for col := range r.n {
				v[i*r.n+col] = int32(m.direct(j, i, col))
			}
		}
		r.want[j] = v
	}
	return r
}
