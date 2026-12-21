package fixture

// Blocks recreates the bare-metal size sweep input, allowing rectangular
// shapes for end-to-end file tests. A is expressed in half units, B in
// whole units. This generator never sees the compressor or the kernel.
func Blocks(m, k, n, vocab, width int, seed uint32) ([]int16, []int8) {
	if min(m, k, n, width, vocab) < 1 || max(m, k, n) > 8192 || width > 128 || vocab > 16 || vocab&(vocab-1) != 0 || seed == 0 {
		panic("invalid block fixture")
	}
	x := seed
	next := func() uint32 {
		x ^= x << 13
		x ^= x >> 17
		x ^= x << 5
		return x
	}
	a, b := make([]int16, m*k), make([]int8, k*n)
	for p := 0; p < k; p += width {
		d := min(width, k-p)
		templates := make([]int16, d*vocab)
		for j := range templates {
			u := next()
			t := int16(1 + u%16)
			if u&16 == 0 {
				t = -t
			}
			templates[j] = t
		}
		for i := range m {
			u := next()
			id := int(u % uint32(vocab))
			mult := int16(1 << ((u >> 16) % 4))
			if int32(u) < 0 {
				mult = -mult
			}
			for j, t := range templates[id*d : (id+1)*d] {
				a[i*k+p+j] = mult * t
			}
		}
	}
	for i := range b {
		b[i] = int8(next()%16) - 8
	}
	return a, b
}
