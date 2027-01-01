package main

// Coordinates of the 8 answers are u0 u1 u2 y0 y1 y2 x0 x1.
var octetRows = [3][8]int{
	{76, -8, 0, 50460, 16, 0, 1, -21},
	{1, 76, 0, -21, 50458, 0, 0, -9},
	{0, 1, 76, -9, -21, 50388, 0, 0},
}

const octetLimit = 331

func octetEncode(x [8]int) (z [3]int) {
	for i, row := range octetRows {
		for j, v := range row {
			z[i] += v * x[j]
		}
	}
	return
}
func octetNear(x, n int) int {
	if x < 0 {
		return -((-x + n/2) / n)
	}
	return (x + n/2) / n
}

// Recover without the right operand and without recomputing any dot.
// Reduce z2 mod 76 before scaling by 5784. This keeps even the largest
// intermediate in int32 on every supported input.
func octetExact(z [3]int) (x [8]int) {
	f := z[0] - 76*z[1] + 5784*(z[2]%76)
	t := f - 439584*octetNear(f, 439584)
	x[7] = octetNear(t, 663)
	x[6] = t - 663*x[7]
	a, b := z[0]-x[6]+21*x[7], z[1]+9*x[7]
	r, s := (76*a+8*b)/5784, (76*b-a)/5784
	u := (z[2] - s) / 76
	const det = 440199
	n := 9*r + 663*s
	lo := n / det
	if n%det < 0 {
		lo--
	}
	for v := lo; v <= lo+1; v++ {
		y := octetNear(r-70*v, 663)
		mid := s + 9*y - 663*v
		if mid < -331 || mid > 331 {
			continue
		}
		w := octetNear(u+9*v, 663)
		x[0], x[1], x[2] = r-70*v-663*y, mid, u+9*v-663*w
		x[3], x[4], x[5] = y, v, w
		return
	}
	panic("invalid octet")
}

// The upper three digits are certified first, using only three
// residual tests. After cancellation the low coordinates use one
// small projection. No wide multiply or division by a variable.
func octetSmall(z [3]int) (x [8]int, ok bool) {
	a, b, c := z[0], z[1], z[2]
	y, v, w := octetNear(a, 50460), octetNear(b, 50458), octetNear(c, 50388)
	e0, e1, e2 := a-50460*y, b-50458*v, c-50388*w
	const d0, d1, d2 = 50460 - 122*331, 50458 - 107*331, 50388 - 107*331
	if max(e0, -e0) >= d0 || max(e1, -e1) >= d1 || max(e2, -e2) >= d2 {
		return x, false
	}
	A, B, C := e0-16*v, e1+21*y, e2+9*y+21*v
	h := octetNear(C, 76)
	s := C - 76*h
	f := A - 76*B + 5784*s
	j := octetNear(f, 439584)
	p := f - 439584*j
	t := octetNear(p, 663)
	u1 := s - 76*j
	return [8]int{B - 76*u1 + 9*t, u1, h + j, y, v, w, p - 663*t, t}, true
}
