package sumcases

// RankGap returns the dense pivot-cost separation family for b=s³.
// All b-by-b blocks have ordinary rank one. Only small members are
// materialized; the size in entries is s^12.
func RankGap(s int) []uint16 {
	if s < 2 || s > 4 {
		panic("sumcases: rank gap size")
	}
	t, b := s*s, s*s*s
	n := b * b
	a := make([]uint16, n*n)
	for i := range b {
		for j := range b {
			u, v := 0, 0
			if i < t {
				u = j % t
			}
			if j < t {
				v = i % t
			}
			for p := range b {
				for q := range b {
					x := uint16(1)
					if p == u {
						x *= 2
					}
					if q == v {
						x *= 2
					}
					a[(i*b+p)*n+j*b+q] = x
				}
			}
		}
	}
	return a
}
