package sumcases

import "math/rand/v2"

// RankTwoMask is the planted orientation of the rank-two test family.
// Row i uses the diagonal and its next (b-1)/2 cyclic positions.
func RankTwoMask(b int) []bool {
	if b < 7 || b > 127 || b%2 == 0 {
		panic("sumcases: odd side between 7 and 127")
	}
	out := make([]bool, b*b)
	for e := range out {
		out[e] = (e%b-e/b+b)%b <= b/2
	}
	return out
}

// MixedRankTwo gives a dense, nonsingular integer matrix with all
// entries distinct. It is the identity modulo two. Every assigned
// bundle contains two pivot vectors u,v and the vectors 2u+t*v.
// Their tags permit exact recovery of both the vector number and the
// bundle coordinate from a single scalar. No labels are supplied to
// the planner.
func MixedRankTwo(b int) []int64 {
	mask := RankTwoMask(b)
	n, N, M := b*b, 2*b*b*b, int64(2*b+1)
	rng := rand.New(rand.NewPCG(20261229, uint64(10000+b)))
	s, t := rng.Perm(N), rng.Perm(N)
	a := make([]int64, n*n)
	pos := 0
	for _, row := range []bool{true, false} {
		for group := range b {
			for fixed := range b {
				// Distinct interpolation weights per bundle; in particular the
				// construction does not require common weights across all lanes.
				coeff := rng.Perm(b - 1)
				for x := range b {
					tag := int64(2*s[pos] + 1)
					if row && fixed == x {
						tag--
					}
					u, v := 1+M*tag, 2+4*M*int64(N)*int64(t[pos]+1)
					pos++

					index := 0
					for delta := range b {
						i, j, p, q := group, (group+delta)%b, x, fixed
						if !row {
							i, j, p, q = j, i, q, p
						}
						if mask[i*b+j] != row {
							continue
						}
						value := u
						if index == 1 {
							value = v
						} else if index > 1 {
							value = 2*u + int64(coeff[index-2]+1)*v
						}
						a[(i*b+p)*n+j*b+q] = value
						index++
					}
				}
			}
		}
	}
	return a
}
