//go:build ignore

// Necessary conditions for a common affine reconstruction of five
// low-byte projections on ternary columns with at most three nonzeros.
package main

import "fmt"

type row [5]int

const prime = 1009

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

// The two largest distinct-input scores are a+b+c and a+b+d,
// counting ties. Deleting one word can remove at most one extreme.
func width(t row) int {
	// Four largest absolute coefficients, retained with multiplicity.
	a, b, c, d := 0, 0, 0, 0
	for _, x := range t {
		x = abs(x)
		switch {
		case x >= a:
			a, b, c, d = x, a, b, c
		case x >= b:
			b, c, d = x, b, c
		case x >= c:
			c, d = x, c
		case x > d:
			d = x
		}
	}
	return 2*(a+b) + c + d
}

// All nonzero five-row minors are multiples of 256^4 strictly below
// prime*256^4 in magnitude. Hence mod prime detects rank five.
func add(basis *[5]row, x row) bool {
	for j := 0; j < 5; j++ {
		if x[j] == 0 {
			continue
		}
		y := &basis[j]
		if y[j] == 0 {
			*y = x
			return true
		}
		for i := j + 1; i < 5; i++ {
			x[i] = (x[i]*y[j] - x[j]*y[i]) % prime
		}
	}
	return false
}

func expect(q bool) {
	if !q {
		panic("unexpected sparse agreement result")
	}
}
func inputs() []row {
	var words []row
	for k := 0; k < 243; k++ {
		var t row
		n, x := 0, k
		for i := range t {
			t[i], x = x%3-1, x/3
			if t[i] != 0 {
				n++
			}
		}
		if n <= 3 {
			words = append(words, t)
		}
	}
	expect(len(words) == 131)
	return words
}
func dot(x, t row) int {
	v := 0
	for j := range x {
		v += x[j] * t[j]
	}
	return v
}
func witness(words []row) {
	d := row{2, 3, 9, 27, 83}
	a := row{1, 3, 9, 86, 114}
	bias := row{0, 0, 1, 4, 0}
	H := [5]row{{-1, 1, 0, -3, 0}, {0, 0, 0, -1, 3}, {1, 0, 3, 1, -1}, {0, 3, -1, 0, 0}, {3, -1, 0, 0, 0}}
	var used [256]bool
	got := 0
	for _, t := range words {
		x := dot(d, t)
		expect(x == int(int8(x)) && !used[uint8(x)])
		used[uint8(x)] = true
		var y row
		for i := range y {
			y[i] = int(int8(a[i]*x+bias[i])) - bias[i]
		}
		good := true
		for i, h := range H {
			good = good && dot(h, y) == 256*t[i]
		}
		expect(good == (t != (row{0, 1, 1, 0, -1}) && t != (row{-1, 0, 0, 1, -1})))
		if good {
			got++
		}
	}
	expect(got == 129)
	fmt.Printf("labels %d, affine agreement %d\n", len(words), got)
}
func rank(rows []row) int {
	var basis [5]row
	r := 0
	for _, x := range rows {
		if add(&basis, x) {
			r++
			if r == 5 {
				return 5
			}
		}
	}
	return r
}

func common(rows, words []row) int {
	best := 0
	for omit := range words {
		var kept []row
		for _, r := range rows {
			lo, hi := 1000, -1000
			for i, t := range words {
				if i != omit {
					v := dot(r, t)
					lo, hi = min(lo, v), max(hi, v)
				}
			}
			if hi-lo <= 255 {
				kept = append(kept, r)
			}
		}
		best = max(best, rank(kept))
	}
	return best
}

func main() {
	words := inputs()
	witness(words)
	var screen [6]int
	var G [127]row
	best := 0
	for a := 1; a <= 127; a++ {
		for b := a + 1; b <= 127; b++ {
			for c := b + 1; 5*c+b+6 <= 255; c++ {
				for d := c + 1; 2*(d+d+1)+c+b <= 255; d++ {
					for e := d + 1; 2*(e+d)+c+b <= 255; e++ {
						n := 0
						for i := 1; i <= 127; i++ {
							r := row{int(int8(i * a)), int(int8(i * b)), int(int8(i * c)), int(int8(i * d)), int(int8(i * e))}
							if width(r) > 255 {
								continue
							}
							G[n] = r
							n++
						}
						r := rank(G[:n])
						screen[r]++
						if r == 5 {
							best = max(best, common(G[:n], words))
						}
					}
				}
			}
		}
	}
	fmt.Println("ranks over F_1009", screen, "best after common omission", best)
	expect(screen == [6]int{0, 601222, 2632954, 1669240, 95425, 7} && best < 5)
}
