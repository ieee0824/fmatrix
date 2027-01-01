package main

// A five-trit byte encodes five right columns at one position in K.
// It selects four overlapping right factors. Each left pair has
// spacing a=b^2, so the endpoint modulus b^4/a is also a.
type fifthRule struct{ a, b int }

func fifthChoice(k int) fifthRule {
	if k < 1 || k > 1152 {
		panic("five-column depth")
	}
	for b := 34; b <= 50; b += 2 {
		if b*b/2 >= k+3 {
			return fifthRule{b * b, b}
		}
	}
	panic("five-column spacing")
}

// The left and right lookup tables depend only on the spacing.
type fifthTables struct {
	rule  fifthRule
	left  [256][3]float32
	right [256][4]float32
}

func makeFifthTables(k int) *fifthTables {
	v := fifthChoice(k)
	t := &fifthTables{rule: v}
	for i := range 243 {
		s := tritTable[i]
		t.left[i] = [3]float32{s[0] + float32(v.a)*s[2], s[1] + float32(v.a)*s[3], s[4]}
		for j := range 4 {
			t.right[i][j] = scaledUnit * (s[j] + float32(v.b)*s[j+1])
		}
	}
	return t
}

func (t *fifthTables) expandLeft(dst []float32, src []byte) {
	q := len(dst) / 5
	a := float32(t.rule.a)
	for i := range q {
		x, y := &t.left[src[2*i]], &t.left[src[2*i+1]]
		out := dst[5*i:][:5]
		out[0], out[1], out[2], out[3], out[4] = x[0], x[1], x[2]+a*y[2], y[0], y[1]
	}
	if len(dst) > 5*q {
		x, y := &t.left[src[2*q]], &t.left[src[2*q+1]]
		tail := [5]float32{x[0], x[1], x[2] + a*y[2], y[0], y[1]}
		copy(dst[5*q:], tail[:])
	}
}

func (t *fifthTables) expandRight(dst []float32, src []byte, h int) {
	if h < 1 || len(src)%h != 0 || len(dst) != 4*len(src) {
		panic("right shape")
	}
	for j := 0; j < len(src); j += h {
		r := dst[j*4:][:4*h]
		x0, x1, x2, x3 := r[:h], r[h:2*h], r[2*h:3*h], r[3*h:]
		for i, code := range src[j:][:h] {
			u := &t.right[code]
			x0[i], x1[i], x2[i], x3[i] = u[0], u[1], u[2], u[3]
		}
	}
}

func fifthCodes(src []int8, k, n int) []byte {
	if k <= 0 || n <= 0 || n%5 != 0 || len(src) != n*k {
		panic("five-trit shape")
	}
	h := n / 5
	out := make([]byte, k*h)
	for l := range k {
		row := src[l*n:][:n]
		for i := range h {
			out[l*h+i] = tritCode(row[i], row[i+h], row[i+2*h], row[i+3*h], row[i+4*h])
		}
	}
	return out
}

// With finite observations the first upper digit follows modulo a.
// Its unique representative in [-K,K] identifies both endpoints.
// Use exact divisions on the scalar tail for a second implementation.
func (v fifthRule) scalar(k, h, col int, x, y, raw []float32) bool {
	var z [4]int
	for i := range z {
		f := raw[col+i*h]
		if !scaledFinite(f) {
			return false
		}
		z[i] = int(f * scaledBack)
	}
	b := int64(v.b)
	num := ((int64(z[3])*b-int64(z[2]))*b+int64(z[1]))*b - int64(z[0])
	den := b * b * b * b
	bias := den / 2
	if num < 0 {
		bias = -bias
	}
	last := int((num + bias) / den)
	for i := 4; i >= 0; i-- {
		r := centeredOdd(last, v.a)
		x[col+i*h] = float32(r)
		y[col+i*h] = float32((last - r) / v.a)
		if i > 0 {
			last = z[i-1] - v.b*last
		}
	}
	return oddAbs(int(y[col])) <= k
}
