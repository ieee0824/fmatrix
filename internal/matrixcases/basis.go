package matrixcases

import "math/bits"

// BasisGrid generates the nested shift examples. The values
// q=4,8,12,16 keep all input coefficients in int64. The asymptotic
// family in ORBIT_BASIS.md uses powers of two and growing precision.
func BasisGrid(q int, damage bool) (a, b []int64, labels []int) {
	if q < 4 || q > 16 || q%4 != 0 {
		panic("basis grid parameter outside fixture bounds")
	}
	n, g, size := q*q, 4*q, q/4
	scale := int64(4 * q)
	base := 4*int64(n)*(scale*(4*int64(g)*int64(n)*int64(n)+1)+1) + 2
	b = make([]int64, 2*g)
	for c := range g {
		b[2*c], b[2*c+1] = 1, int64(c)
	}
	labels = make([]int, n)
	a = make([]int64, n*n)
	for row := range n {
		i := (41*row + 11) % n
		c := i / size
		labels[row] = c
		for col := range n {
			j := (37*col + 17) % n
			u, t := j/q, j%q
			v := t
			if u%2 == 1 {
				v = q - 1 - t
			}
			flag := 0
			switch {
			case c < q-1:
				if c < u {
					flag = 1
				}
			case c < 2*q-2:
				if c-q+1 < v {
					flag = 1
				}
			case c >= 2*q && c < 3*q:
				z := c - 2*q
				step := u
				if t >= q/2 && z < 2*(t-q/2+1) {
					step = (u + 1) % q
				}
				flag = bits.OnesCount(uint(z&step)) & 1
			}
			val := base*int64(1+n*i+j) + scale*int64(4*c*j*j+flag)
			if i <= j {
				val++
			}
			if j%2 != 0 {
				val = -val
			}
			if damage && i == (j+5)%n {
				val = 1 - val
			}
			a[row*n+col] = val
		}
	}
	return a, b, labels
}
