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

// JoinedLayers uses k=lcm(2,...,d+1). In both halves, the first
// size-two group drops its incidence with core 0. Join those two
// cores to one another. The two first size-three groups preserve all
// lost paths, the degrees of all cores are still d, and the single
// pattern now has a connected support graph.
func JoinedLayers(d, tile int) ([]int64, int) {
	k := 1
	for j := 2; j <= d+1; j++ {
		if j > 9 {
			panic("sumcases: layer dimensions")
		}
		x, y := k, j
		for y != 0 {
			x, y = y, x%y
		}
		k *= j / x
	}
	a, m := Layers(d, k, tile)
	z := m/tile - k
	for i := range tile {
		for j := range tile {
			a[(z*tile+i)*m+j] = a[i*m+j]
			a[i*m+j] = 0
			a[(z*tile+i)*m+k*tile+j] = 0
		}
	}
	return a, m
}
