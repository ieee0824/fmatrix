package factorgrid

import "testing"

// Adapt the dependency graph of Sussman's separate eight-point
// construction (section 2) to the positive integer core. In contrast
// to the overlapping schedule, not all odd first-stage sums occur.
func nineteen(x [8]int64, q int64) (y [8]int64) {
	d := q - 1
	h1, h2 := x[0]+x[1], q*x[4]+x[5]
	h3, h4 := x[2]+x[3], x[6]+q*x[7]
	l, r := h1+h2, h3+h4
	s := l + r
	a, b := s+d*x[1], s+d*x[2]
	u, v := a-d*x[4], b-d*x[7]
	y[4], y[6] = u+d*h3, q*u-d*h4
	y[2] = a + d*x[5]
	y[0] = y[2] + d*r
	y[7], y[5] = v+d*h1, q*v-d*h2
	y[1] = b + d*x[6]
	y[3] = y[1] + d*l
	return
}

// Every entry of both matrices is a polynomial of degree <=2 in Q.
// Three bases certify the whole identity over the integers.
func TestParityNineteen(t *testing.T) {
	for q := int64(2); q <= 4; q++ {
		for j := range 8 {
			var x [8]int64
			x[j] = 1
			for i, a := range nineteen(x, q) {
				if a != parityEntry(i, j, q) {
					t.Fatal(i, j, q, a)
				}
			}
		}
	}
}
