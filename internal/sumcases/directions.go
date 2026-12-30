package sumcases

// RepeatedDirections assigns each local bundle a plane with t directions,
// each repeated with a different multiplier. A block's lanes use different
// permutations. The output matrix is the identity modulo 2. The mask is
// for checking only. Reject parameters outside the tested finite examples.
func RepeatedDirections(t int, balanced bool) (a []int64, mask []bool, b int) {
	if t < 3 || t > 5 || balanced && t != 3 {
		panic("sumcases: directions")
	}
	b = t * t
	seed := uint32(3)
	if balanced {
		b *= 2
		seed = 1
	}
	draw := func(m uint32) int64 {
		seed ^= seed << 13
		seed ^= seed >> 17
		seed ^= seed << 5
		return int64(seed % m)
	}
	n := b * b
	a = make([]int64, n*n)
	mask = make([]bool, n)
	for _, row := range []bool{true, false} {
		groups, count := b, b-t
		if !row {
			groups, count = t, b
		}
		if balanced {
			groups, count = b, b/2
		}
		for i := range groups {
			for h := range b {
				u, v := make([]int64, b), make([]int64, b)
				for z := range b {
					u[z] = 2 * (1 + draw(1000000000))
					if z == h && (balanced && row || !balanced && (!row || i >= t)) {
						u[z]--
					}
				}
				for z := range b {
					v[z] = 2 * (1 + draw(1000000000))
				}
				dirs := [][2]int64{{1, 0}, {0, 1}}
				for len(dirs) < t {
					num, den := 2+2*draw(49), 3+2*draw(49)
					ok := true
					for _, z := range dirs {
						if z[0]*den == z[1]*num {
							ok = false
							break
						}
					}
					if ok {
						dirs = append(dirs, [2]int64{num, den})
					}
				}
				seen := make([][301]bool, t)
				for offset := range count {
					l := (offset%t + offset/t*h) % t
					f := int64(1)
					if offset >= t {
						for {
							f = 2 + 2*draw(150)
							if !seen[l][f] {
								break
							}
						}
						seen[l][f] = true
					}
					// Align the first representative and pivot order with the
					// ordinary cyclic traversal. The planner receives no hint.
					bi, bj := i, t+(max(0, i-t)+offset)%(b-t)
					if balanced {
						bj = (i + offset) % b
					}
					if !row {
						bi, bj = (i+offset)%b, i
						if balanced {
							bi = (bi + 1) % b
						}
					}
					if row {
						mask[bi*b+bj] = true
					}
					for z := range b {
						p, q := z, h
						if !row {
							p, q = q, p
						}
						a[(bi*b+p)*n+bj*b+q] = f * (dirs[l][0]*u[z] + dirs[l][1]*v[z])
					}
				}
			}
		}
	}
	return
}
