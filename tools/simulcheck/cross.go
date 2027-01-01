package main

// Each byte names five trits. The controls below keep the byte count,
// order of output coefficients, lookup stride, and two-row product fixed.
// Use separate left tables so that none doubles as the right-hand table.
var apartTable = tritTable
var middleTable, oneTable = crossingTables()

func crossingTables() (middle, one [256][5]float32) {
	for j, x := range tritTable {
		middle[j] = [5]float32{x[0] + 4096*x[1], x[2], x[3], x[4]}
		copy(one[j][:], pairedTable[j][:])
	}
	return
}

// For each group of five pairs put either all five pairs across
// the two bytes, or only the middle three. The one-crossing version
// is the five-trit representation in storeRows.
func crossEncodings(src []int8, m, k int) (apart, middle []byte) {
	if m < 1 || k < 1 || len(src) != m*k {
		panic("invalid crossing shape")
	}
	h := (m + 1) / 2 * k
	apart = make([]byte, 2*((h+4)/5))
	middle = make([]byte, len(apart))
	for i := 0; i < h; i += 5 {
		var x, u [5]int8
		copy(x[:], src[i:h])
		if h+i < len(src) {
			copy(u[:], src[h+i:])
		}
		j := 2 * (i / 5)
		apart[j], apart[j+1] = tritCode(x[0], x[1], x[2], x[3], x[4]), tritCode(u[0], u[1], u[2], u[3], u[4])
		middle[j], middle[j+1] = tritCode(x[0], u[0], x[1], x[2], x[3]), tritCode(x[4], u[4], u[1], u[2], u[3])
	}
	return
}

func readApart(dst []float32, src []byte) {
	q := len(dst) / 5
	for j := range q {
		p, s := dst[j*5:][:5], src[2*j:][:2]
		x, y := &apartTable[s[0]], &apartTable[s[1]]
		p[0], p[1], p[2], p[3], p[4] = x[0]+4096*y[0], x[1]+4096*y[1], x[2]+4096*y[2], x[3]+4096*y[3], x[4]+4096*y[4]
	}
	if 5*q < len(dst) {
		x, y := &apartTable[src[2*q]], &apartTable[src[2*q+1]]
		for i := range len(dst) - 5*q {
			dst[5*q+i] = x[i] + 4096*y[i]
		}
	}
}

func readMiddle(dst []float32, src []byte) {
	q := len(dst) / 5
	for j := range q {
		p, s := dst[j*5:][:5], src[2*j:][:2]
		x, y := &middleTable[s[0]], &middleTable[s[1]]
		p[0], p[1], p[2], p[3], p[4] = x[0], x[1]+4096*y[1], x[2]+4096*y[2], x[3]+4096*y[3], y[0]
	}
	if 5*q < len(dst) {
		x, y := &middleTable[src[2*q]], &middleTable[src[2*q+1]]
		v := [5]float32{x[0], x[1] + 4096*y[1], x[2] + 4096*y[2], x[3] + 4096*y[3], y[0]}
		copy(dst[5*q:], v[:])
	}
}

func readOne(dst []float32, src []byte) {
	q := len(dst) / 5
	for j := range q {
		p, s := dst[j*5:][:5], src[2*j:][:2]
		x, y := &oneTable[s[0]], &oneTable[s[1]]
		p[0], p[1], p[2], p[3], p[4] = x[0], x[1], x[2]+4096*y[2], y[0], y[1]
	}
	if 5*q < len(dst) {
		x, y := &oneTable[src[2*q]], &oneTable[src[2*q+1]]
		v := [5]float32{x[0], x[1], x[2] + 4096*y[2], y[0], y[1]}
		copy(dst[5*q:], v[:])
	}
}
