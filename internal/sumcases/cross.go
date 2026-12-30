package sumcases

import "math/rand/v2"

// Cross is dense, nonsingular and entrywise distinct. Each block
// type occurs in one row star and one column star. b must be a
// multiple of four. The dimension of the full matrix is b*b.
func Cross(b int) []int64 {
	if b < 4 || b > 128 || b%4 != 0 {
		panic("sumcases: cross size")
	}
	n := b * b
	base := int64(2*n + 3)
	a := make([]int64, n*n)
	rng := rand.New(rand.NewPCG(20261229, uint64(9000+b)))
	// Leave two adjacent off-diagonal codes consecutive so that
	// each pattern has content one. Shuffle the other codes.
	order := make([][]int, b)
	for t := range b {
		p := rng.Perm(n - 2)
		for i := range p {
			p[i] += 2
		}
		order[t] = append(p, 0, 1)
		// Move 0,1 to the first row, positions 1 and 2.
		order[t][1], order[t][n-2] = order[t][n-2], order[t][1]
		order[t][2], order[t][n-1] = order[t][n-1], order[t][2]
	}
	for i := range b {
		for j := range b {
			t := i
			if (i+j)%b >= b/2 {
				t = j
			}
			factor := int64(2 * (i*b + j + 1))
			if i == j {
				factor++
			}
			for u := range b {
				for v := range b {
					x := int64(2*(t*n+order[t][u*b+v]) + 1)
					if u == v {
						x++
					}
					a[(i*b+u)*n+j*b+v] = factor * (base*x + 1)
				}
			}
		}
	}
	return a
}
