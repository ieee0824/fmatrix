package main

// A byte carries five trits (0..242), or four (0..80) in the control.
// Encode only validated ternary input. Read-only tables are independent
// of the matrices. They are deliberately indexed by whole bytes.
type storedRows struct {
	dense, five, four []byte
}

var tritTable, pairedTable = rowTables()

func rowTables() (plain [256][5]float32, paired [256][3]float32) {
	for i := range 243 {
		h := i
		for j := range 5 {
			plain[i][j] = float32(h%3 - 1)
			h /= 3
		}
		q := plain[i]
		paired[i] = [3]float32{q[0] + 4096*q[2], q[1] + 4096*q[3], q[4]}
	}
	return
}

func tritCode(a, b, c, d, e int8) byte {
	return byte(int(a) + 3*int(b) + 9*int(c) + 27*int(d) + 81*int(e) + 121)
}

func storePlain(src []int8) []byte {
	x := make([]byte, (len(src)+4)/5)
	for i := range x {
		var p [5]int8
		copy(p[:], src[5*i:])
		x[i] = tritCode(p[0], p[1], p[2], p[3], p[4])
	}
	return x
}

func storeRows(src []int8, m, k int) storedRows {
	if m < 1 || k < 1 || k > 2047 || len(src) != m*k {
		panic("storage shape")
	}
	return packRowBytes(src, m, k)
}

// The storage layout does not depend on the allowed depth. Callers
// must enforce the bound for their own pair decoder. In particular,
// plain separation needs k<=2047 whereas checked pairs can go further.
func packRowBytes(src []int8, m, k int) storedRows {
	if m < 1 || k < 1 || len(src) != m*k {
		panic("paired byte layout")
	}
	n := (m + 1) / 2 * k
	l, h := src[:n], src[n:]
	out := storedRows{storePlain(src), make([]byte, 2*((n+4)/5)), make([]byte, (n+1)/2)}
	for i := 0; i < n; i += 5 {
		var a, b [5]int8
		copy(a[:], l[i:])
		if i < len(h) {
			copy(b[:], h[i:])
		}
		// Each byte supplies two complete pairs. Its fifth trit
		// supplies one digit of a pair spanning the two bytes.
		out.five[2*(i/5)] = tritCode(a[0], a[1], b[0], b[1], a[2])
		out.five[2*(i/5)+1] = tritCode(a[3], a[4], b[3], b[4], b[2])
	}
	for i := 0; i < n; i += 2 {
		var a, b [2]int8
		copy(a[:], l[i:])
		if i < len(h) {
			copy(b[:], h[i:])
		}
		out.four[i/2] = tritCode(a[0], a[1], b[0], b[1], -1)
	}
	return out
}

func readPlain(dst []float32, src []byte) {
	q := len(dst) / 5
	for j, c := range src[:q] {
		p := dst[5*j:][:5]
		r := &tritTable[c]
		p[0], p[1], p[2], p[3], p[4] = r[0], r[1], r[2], r[3], r[4]
	}
	if q*5 < len(dst) {
		copy(dst[q*5:], tritTable[src[q]][:])
	}
}

func readFive(dst []float32, src []byte) {
	q := len(dst) / 5
	for j := range q {
		p, s := dst[j*5:][:5], src[2*j:][:2]
		x, y := &pairedTable[s[0]], &pairedTable[s[1]]
		p[0], p[1], p[2], p[3], p[4] = x[0], x[1], x[2]+4096*y[2], y[0], y[1]
	}
	if 5*q < len(dst) {
		x, y := &pairedTable[src[2*q]], &pairedTable[src[2*q+1]]
		v := [5]float32{x[0], x[1], x[2] + 4096*y[2], y[0], y[1]}
		copy(dst[5*q:], v[:])
	}
}

// A panel can begin partway through a group of five. Decode just
// its first partial group separately, without changing the file format.
func readFiveAt(dst []float32, src []byte, offset int) {
	src = src[2*(offset/5):]
	if start := offset % 5; start != 0 && len(dst) != 0 {
		var first [5]float32
		readFive(first[:], src)
		n := copy(dst, first[start:])
		src, dst = src[2:], dst[n:]
	}
	readFive(dst, src)
}

func readFour(dst []float32, src []byte) {
	q := len(dst) / 2
	for j, c := range src[:q] {
		x := &pairedTable[c]
		p := dst[2*j:][:2]
		p[0], p[1] = x[0], x[1]
	}
	if q*2 < len(dst) {
		dst[q*2] = pairedTable[src[q]][0]
	}
}
