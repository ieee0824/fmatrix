package sumcases

// Layers has one pattern. Each half of the graph has k columns of
// degree d. Layer j partitions them into groups of j, one row per
// group. The second half transposes the rule. k is divisible by
// every j between 2 and d+1. The two halves are vertex-disjoint.
func Layers(d, k, tile int) ([]int64, int) {
	if d < 3 || d > 8 || k <= 0 || k > 100000 || tile <= 0 {
		panic("sumcases: layer dimensions")
	}
	z := 0
	for j := 2; j <= d+1; j++ {
		if k%j != 0 {
			panic("sumcases: indivisible layer")
		}
		z += k / j
	}
	if tile > 8192/(k+z) {
		panic("sumcases: oversized layers")
	}
	m := (k + z) * tile
	a := make([]int64, m*m)
	fill := func(i, j int) {
		c := int64(2 + (i*(k+z)+j)%103)
		for p := range tile {
			for q := range tile {
				// The leading 1 gives content one. No zeros within a block.
				a[(i*tile+p)*m+j*tile+q] = c * int64(1+((p*tile+q)*191)%127)
			}
		}
	}
	row := 0
	for size := 2; size <= d+1; size++ {
		for i := 0; i < k; i += size {
			for j := i; j < i+size; j++ {
				fill(row, j)
				fill(z+j, k+row)
			}
			row++
		}
	}
	return a, m
}
