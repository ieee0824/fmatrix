package main

// One pair of rows against three columns. a=t*b with t|b, so a
// divides b^2. The two primary observations are
// z0=T0+b*T1 and z1=T1+b*T2, where Ti=xi+a*yi.
// When t>1 a shared observation of selected y0 digits closes the gap.
type coupleRule struct{ a, b, t, m, g int }

func coupleChoice(k int, extra bool) coupleRule {
	if k < 1 || k > 1024 {
		panic("coupled depth")
	}
	var b, t, g int
	switch {
	case k <= 384:
		b, t, g = 384, 1, 1
		if extra {
			b, t, g = 224, 2, 8
		}
	case k <= 512:
		b, t, g = 448, 1, 1
		if extra {
			b, t, g = 256, 2, 8
		}
	case k <= 640:
		b, t, g = 512, 1, 1
		if extra {
			b, t, g = 280, 2, 8
		}
	case k <= 768:
		b, t, g = 312, 2, 8
		if extra {
			g = 4
		}
	default:
		b, t, g = 204, 4, 5
		if extra {
			g = 4
		}
	}
	return coupleRule{b * t, b, t, t * t, g}
}

func (v coupleRule) checkWidth(h int) int {
	if v.t == 1 {
		return 0
	}
	return (h + v.g - 1) / v.g
}

func (v coupleRule) words(x [6]int) (int, int) {
	s := x[0] + v.a*x[3]
	t := x[1] + v.a*x[4]
	u := x[2] + v.a*x[5]
	return s + v.b*t, t + v.b*u
}

// Integer reference for tails. Candidates need not be correct:
// their complete reconstruction of the two observations, the four
// range tests and (for t>1) the shared check certify accepted digits.
func (v coupleRule) guess(z, s int) (x [6]int) {
	near := func(y, n int) int { return (y - centeredOdd(y, n)) / n }
	a, b := v.a, v.b
	p := near(s, b)
	h0, h1 := near(z, a*b), near(s, a*b)
	x[1] = s - b*p
	u := z - b*x[1]
	q := near(u, a)
	x[0] = u - a*q
	x[2] = p - v.t*h0 - a*h1
	x[3] = q - b*h0
	x[4], x[5] = h0, h1
	return
}
func (v coupleRule) certify(x [6]int, wx, wy int, square bool) bool {
	if v.a <= wx || v.a <= wy {
		return false
	}
	if wy+oddAbs(x[3]) >= v.a {
		return false
	}
	bound := v.a - wx
	for _, z := range x[:3] {
		if oddAbs(z) >= bound {
			return false
		}
	}
	return !square || x[0]*x[0]+x[1]*x[1]+x[2]*x[2] < bound*bound
}

// The post-check only needs a third of the original right matrix
// in bytes. Each entry is a triple in the same order as the output.
var coupleTrits = func() (out [27][3]int32) {
	for j := range out {
		x := j
		for i := range out[j] {
			out[j][i] = int32(x%3 - 1)
			x /= 3
		}
	}
	return
}()

func (v coupleRule) pack(k, h int, right []int8) ([]byte, []float32, []float32) {
	if h <= 0 || len(right) != 3*k*h {
		panic("coupled columns")
	}
	span := v.checkWidth(h)
	code := make([]byte, k*h)
	raw := make([]float32, 2*k*h)
	aux := make([]float32, k*span)
	for i := range k {
		row := right[3*h*i:][:3*h]
		for j := range h {
			x, y, z := int(row[j]), int(row[j+h]), int(row[j+2*h])
			code[i*h+j] = byte(x + 3*y + 9*z + 13)
			raw[2*i*h+j] = float32(x+v.b*y) * scaledUnit
			raw[2*i*h+j+h] = float32(y+v.b*z) * scaledUnit
			if span != 0 {
				pos := i*span + j%span
				aux[pos] = aux[pos]*float32(v.m) + scaledUnit*float32(x)
			}
		}
	}
	return code, raw, aux
}
