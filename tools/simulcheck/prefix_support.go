package main

func prefixTable(mixed bool) (t [243][2]float32) {
	for i := range t {
		var x [5]int32
		for j, y := range tritTable[i] {
			x[j] = int32(y)
		}
		z := prefixEncode(x, mixed)
		t[i] = [2]float32{float32(z[0]) * scaledUnit, float32(z[1]) * scaledUnit}
	}
	return
}

// Split the rare exact retry into chunks so the signed 64-bit accumulator
// and the biased result stay in range. The last chunk uses the same table.
func prefixRepair(table *roomRepair, a []float32, code []byte, h, col int) (x [5]int) {
	for start := 0; start < len(a); start += 3072 {
		var z int64
		for i := start; i < min(len(a), start+3072); i++ {
			z += int64(a[i]) * table.lookup[code[i*h+col]]
		}
		for j, y := range table.restore(z) {
			x[j] += y
		}
	}
	return
}
