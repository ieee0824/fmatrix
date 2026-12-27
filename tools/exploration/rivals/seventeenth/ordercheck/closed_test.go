package main

import "testing"

// Evaluate the formulas independently of the h, t and k loops in the
// search. The optimal gap jump is returned as a length, not a column.
func closed(a, q, h int) (gap, jump, best int) {
	r := min(a, (2*q+1)/3)
	s := q - r
	gap = q*r - r*(r-1)/2 + 1 - r*r/4
	if r == a {
		s = a / 2
		gap--
	}
	if q < a {
		return gap, s + 1, gap
	}
	save := min(q-a+1, (h*q-(h-1)*(h-2)/2)/(h+1))
	return gap, s + 1, min(gap, broom(a, q)-save)
}

func TestClosed(t *testing.T) {
	for a := 3; a <= 50; a++ {
		for q := 3; q <= 50; q++ {
			gap := gapJump(a, q)
			short := broom(a, q)
			for h := 1; h <= a; h++ {
				g, j, d := closed(a, q, h)
				got := 0
				for k := j; k <= min(q, a+1); k++ {
					got = max(got, broom(a, k)-(k-j)*(j-1)+(q-k)*(k-1))
				}
				for u := 1; u < q; u++ {
					v := max(0, u+1-h)
					save := (u+1)*(u+2)/2 - v*(v+1)/2 - 1
					short = min(short, broom(a, q)-min(save, max(0, q-max(u, a-1))))
				}
				A := a * a / 4
				improves := q >= a+A && h*(q-A-1) >= A+1+(h-1)*(h-2)/2
				if improves != (d < gap) {
					t.Fatalf("a=%d q=%d h=%d incorrect threshold", a, q, h)
				}
				if g != gap || g != got || d != min(gap, short) || j < 2 || j > min(q-1, a) {
					t.Fatalf("a=%d q=%d h=%d closed=%d,%d jump=%d got=%d expected=%d,%d", a, q, h, g, d, j, got, gap, min(gap, short))
				}
			}
		}
	}
}
