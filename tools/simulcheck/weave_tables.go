package main

// Tables are independent of both matrices. A particular method reads
// only its own fields. The lookup address is always one complete byte.
type weTables struct {
	rule    scaledRule
	both    [4][256][3]float32
	low     [256][5]float32
	four    [2][256][5]float32
	outer   [256][3]float32
	head    [256][4]float32
	tail    [256][6]float32
	mid, hi [256][5]float32
	check   [8][256][5]float32
}

func (t *weTables) init(v scaledRule) {
	t.rule = v
	b, c := float32(v.b), float32(v.c)
	for index, x := range tritTable {
		for i := range 4 {
			t.both[i][index] = [3]float32{
				scaledUnit * (x[0] + b*(x[1]+c*x[2])),
				scaledUnit * b * (x[3] + c*x[4]),
				scaledUnit * (float32(v.weights[i])*x[1] + float32(v.weights[i+4])*x[3]),
			}
		}
		for i := range 5 {
			t.low[index][i] = scaledUnit * x[i]
			t.mid[index][i] = scaledUnit * b * x[i]
			t.hi[index][i] = scaledUnit * b * c * x[i]
			for pos := range 8 {
				t.check[pos][index][i] = scaledUnit * float32(v.weights[pos]) * x[i]
			}
		}
		for j := range 2 {
			a := &t.four[j][index]
			a[4] = 0
			for i := range 4 {
				a[i] = scaledUnit * b * x[i]
				a[4] += scaledUnit * float32(v.weights[4*j+i]) * x[i]
			}
			a[0] += scaledUnit * x[4]
		}
		t.outer[index] = [3]float32{
			scaledUnit * (x[0] + b*c*x[1]),
			scaledUnit * (x[2] + b*c*x[3]),
			scaledUnit * b * c * x[4],
		}
		t.head[index] = [4]float32{
			scaledUnit * (x[0] + b*(x[1]+c*x[2])),
			scaledUnit * b * x[3], scaledUnit * b * x[4],
			scaledUnit * (float32(v.weights[0])*x[1] + float32(v.weights[1])*x[3] + float32(v.weights[2])*x[4]),
		}
		z := &t.tail[index]
		z[5] = 0
		for i := range 5 {
			z[i] = scaledUnit * b * x[i]
			z[5] += scaledUnit * float32(v.weights[3+i]) * x[i]
		}
	}
}

// Four complete triples and four missing one low digit. The last
// four bytes in a five-lane block each supply five low digits.
func (t *weTables) seven(dst []float32, src []byte, q int) {
	tail := src[4*q:]
	for j := 0; j < q; j += 5 {
		code := tail[(j/5)*4:][:4]
		a, b := &t.low[code[0]], &t.low[code[1]]
		c, d := &t.low[code[2]], &t.low[code[3]]
		for r := range 5 {
			i := j + r
			p := src[4*i:][:4]
			w, x := &t.both[0][p[0]], &t.both[1][p[1]]
			y, z := &t.both[2][p[2]], &t.both[3][p[3]]
			dst[i], dst[q+i], dst[2*q+i], dst[3*q+i] = w[0], x[0], y[0], z[0]
			dst[4*q+i], dst[5*q+i] = w[1]+a[r], x[1]+b[r]
			dst[6*q+i], dst[7*q+i] = y[1]+c[r], z[1]+d[r]
			dst[8*q+i] = (w[2] + x[2]) + (y[2] + z[2])
		}
	}
}

func (t *weTables) padded(dst []float32, src []byte, q int) {
	for i := range q {
		p := src[5*i:][:5]
		a, b := &t.both[0][p[0]], &t.both[1][p[1]]
		c, d := &t.both[2][p[2]], &t.both[3][p[3]]
		x := &t.low[p[4]]
		dst[i], dst[q+i], dst[2*q+i], dst[3*q+i] = a[0], b[0], c[0], d[0]
		dst[4*q+i], dst[5*q+i] = a[1]+x[0], b[1]+x[1]
		dst[6*q+i], dst[7*q+i] = c[1]+x[2], d[1]+x[3]
		dst[8*q+i] = (a[2] + b[2]) + (c[2] + d[2])
	}
}

// Two groups of four middle digits per lane. Two low digits sit
// alongside the middles. The other bytes supply six outer pairs and
// the two missing high digits. All nine additions are independent.
func (t *weTables) flat(dst []float32, src []byte, q int) {
	for i := range q {
		p := src[5*i:][:5]
		a, b := &t.four[0][p[0]], &t.four[1][p[1]]
		r, s, u := &t.outer[p[2]], &t.outer[p[3]], &t.outer[p[4]]
		dst[i], dst[q+i] = a[0]+r[2], a[1]+r[0]
		dst[2*q+i], dst[3*q+i] = a[2]+s[0], a[3]+u[0]
		dst[4*q+i], dst[5*q+i] = b[0]+s[2], b[1]+r[1]
		dst[6*q+i], dst[7*q+i] = b[2]+s[1], b[3]+u[1]
		dst[8*q+i] = a[4] + b[4]
	}
}

// Three and five middle digits leave one whole triple in the
// first byte. Two lanes share a byte for the final outer pair.
func (t *weTables) flat8(dst []float32, src []byte, q int) {
	for i := range q {
		p := src[5*i:][:5]
		a, b := &t.head[p[0]], &t.tail[p[1]]
		r, s, u := &t.outer[p[2]], &t.outer[p[3]], &t.outer[p[4]]
		x := &t.outer[src[5*q+i/2]]
		dst[i], dst[q+i] = a[0], a[1]+r[0]
		dst[2*q+i], dst[3*q+i] = a[2]+r[1], b[0]+s[0]
		dst[4*q+i], dst[5*q+i] = b[1]+s[1], b[2]+u[0]
		dst[6*q+i], dst[7*q+i] = b[3]+u[1], b[4]+x[i%2]
		dst[8*q+i] = a[3] + b[5]
	}
}

// Store each of the three positions in its own five-lane byte.
// Use independent table entries for the scaled primary and check.
// The first check contribution initializes the sum without an add.
func (t *weTables) planes(dst []float32, src []byte, q int) {
	for j := 0; j < q; j += 5 {
		var v [5]float32
		for i := range 8 {
			p := src[24*(j/5)+3*i:][:3]
			x, y, z := &t.low[p[0]], &t.mid[p[1]], &t.hi[p[2]]
			h := &t.check[i][p[1]]
			w := dst[q*i+j:][:5]
			for r := range 5 {
				w[r] = x[r] + y[r] + z[r]
			}
			if i == 0 {
				v = *h
			} else {
				for r := range 5 {
					v[r] += h[r]
				}
			}
		}
		copy(dst[8*q+j:], v[:])
	}
}

func (t *weTables) row(dst []float32, src []byte, q int, f weKind) {
	switch f {
	case weSeven:
		t.seven(dst, src, q)
	case wePadded:
		t.padded(dst, src, q)
	case weFlat:
		t.flat(dst, src, q)
	case weFlat8:
		t.flat8(dst, src, q)
	case wePlanes:
		t.planes(dst, src, q)
	default:
		panic("byte layout")
	}
}

func (f weKind) tableWords() int {
	switch f {
	case weSeven, wePadded:
		return 256 * (4*3 + 5)
	case weFlat:
		return 256 * (2*5 + 3)
	case weFlat8:
		return 256 * (4 + 6 + 3)
	case wePlanes:
		return 256 * (3 + 8) * 5
	}
	panic("byte layout")
}
