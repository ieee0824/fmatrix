package sumcases

import "math/rand/v2"

// IrregularTwo uses the same pivot rank but an unrelated assignment,
// unequal bundle lengths and varying BOTH interpolation coefficients.
// Its identity modulo 2 is independent of the seed. Entries need not
// be distinct. The mask is returned only for checks outside the planner.
func IrregularTwo(b int, seed uint64) ([]int64, []bool) {
	if b < 11 || b > 47 {
		panic("sumcases: irregular side")
	}
	rng := rand.New(rand.NewPCG(20261230, seed))
	n := b * b
	mask := make([]bool, n)
	// Demand at least three vectors per planted bundle and leave room
	// for the two pivots of the opposite bundle at every position.
	for attempts := 0; ; attempts++ {
		if attempts >= 10000 {
			panic("irregular rejection budget")
		}
		across, down := make([]int, b), make([]int, b)
		for e := range mask {
			i, j := e/b, e%b
			mask[e] = i == j || rng.IntN(2) == 1
			if mask[e] {
				across[i]++
			} else {
				down[j]++
			}
		}
		ok := true
		for i := range b {
			ok = ok && across[i] >= 3 && down[i] >= 3
		}
		if ok {
			break
		}
	}
	a := make([]int64, n*n)
	for _, row := range []bool{true, false} {
		for group := range b {
			for pos := range b {
				u, v := make([]int64, b), make([]int64, b)
				for z := range b {
					u[z] = 2 * int64(1+rng.IntN(1<<17))
					v[z] = 2 * int64(1+rng.IntN(1<<17))
					if row && z == pos {
						u[z]++
					}
				}
				// Positive dependent coefficients use an even first entry.
				// Resample only collinear pairs within this bundle.
				var us, vs []int64
				for offset := range b {
					i, j := group, (group+offset)%b
					if !row {
						i, j = j, i
					}
					if mask[i*b+j] != row {
						continue
					}

					h, k := int64(1), int64(0)
					if len(us) == 1 {
						h, k = 0, 1
					} else if len(us) > 1 {
						for {
							h, k = 2*int64(1+rng.IntN(b)), int64(1+rng.IntN(2*b))
							ok := true
							for l, x := range us {
								if h*vs[l] == x*k {
									ok = false
									break
								}
							}
							if ok {
								break
							}
						}
					}
					us, vs = append(us, h), append(vs, k)
					for z := range b {
						p, q := z, pos
						if !row {
							p, q = q, p
						}
						a[(i*b+p)*n+j*b+q] = h*u[z] + k*v[z]
					}
				}
			}
		}
	}
	return a, mask
}

// ProbeTrap makes the first coordinate misleading for Probe. Every
// other coordinate in a block row is a rank-one family.
func ProbeTrap(b int) []int64 {
	if b < 2 || b > 64 {
		panic("sumcases: trap side")
	}
	n := b * b
	a := make([]int64, n*n)
	for k := range a {
		i, j, p, q := k/n/b, (k%n)/b, (k/n)%b, k%b
		a[k] = 1
		if q == 0 && p == j || q > 0 && i == q {
			a[k]++
		}
	}
	return a
}
