package factorgrid

// ParityMethod chooses the arithmetic for the same input matrix,
// working vector, endpoint scales and number of changing right sides.
type ParityMethod uint8

const (
	// AxisByAxis computes a pair of outputs on every edge.
	AxisByAxis ParityMethod = iota
	// DisjointPairs reuses one sum on each disjoint pair of axes.
	DisjointPairs
	// Overlap reuses a sum at every transition, retaining only
	// one side of each edge for two consecutive generations.
	Overlap
	// FusedOverlap applies two transitions of Overlap in one pass.
	FusedOverlap
	// EndOverlap combines only the first and last half updates.
	EndOverlap
)

func (m ParityMethod) overlap() bool { return m >= Overlap && m <= EndOverlap }

// hi[t] is the component at vertex o_t on the high side (weight
// one from its neighbor). lo[t] begins at o_t XOR e_1. The index
// basis is e_1 XOR e_2, ..., e_(k-1) XOR e_k, so changing the
// pairing from axis r to r+1 exchanges low partners t and t XOR
// 2^(r-1). The opposite edge has weight Q and d=Q-1.
func singleParity(hi, lo []int64, d int64) {
	h := len(hi)
	for step := 1; step < h; step *= 2 {
		for start := 0; start < h; start += 2 * step {
			end := start + step
			if d == 1 {
				for i := start; i < end; i++ {
					j := i + step
					a, b := hi[i], hi[j]
					u, v := a+lo[i], b+lo[j]
					hi[i], hi[j] = u, v
					lo[i], lo[j] = v+b, u+a
				}
			} else {
				for i := start; i < end; i++ {
					j := i + step
					a, b := hi[i], hi[j]
					u, v := a+lo[i], b+lo[j]
					hi[i], hi[j] = u, v
					lo[i], lo[j] = v+d*b, u+d*a
				}
			}
		}
	}
	lastParity(hi, lo, d, 0)
}

func lastParity(hi, lo []int64, d int64, mask int) {
	if d == 1 {
		for i, a := range hi {
			j := i ^ mask
			z := a + lo[j]
			hi[i], lo[j] = z, z+a
		}
	} else {
		for i, a := range hi {
			j := i ^ mask
			z := a + lo[j]
			hi[i], lo[j] = z, z+d*a
		}
	}
}

// This version leaves the low half in the original e_1 labelling,
// using a mask within the contiguous run to address each partner.
func pairedParity(hi, lo []int64, d int64) {
	h := len(hi)
	step := 1
	for ; step < h; step *= 4 {
		for start := 0; start < h; start += 2 * step {
			end := start + step
			if d == 1 {
				for i := start; i < end; i++ {
					j := i + step
					r := i ^ (step - 1)
					a, b := hi[i], hi[j]
					x, y := a+lo[r], b+lo[r+step]
					s := x + y
					u, v := s+b, s+a
					hi[i], hi[j] = u, v
					lo[r], lo[r+step] = v+y, u+x
				}
			} else {
				for i := start; i < end; i++ {
					j := i + step
					r := i ^ (step - 1)
					a, b := hi[i], hi[j]
					x, y := a+lo[r], b+lo[r+step]
					s := x + y
					u, v := s+d*b, s+d*a
					hi[i], hi[j] = u, v
					lo[r], lo[r+step] = v+d*y, u+d*x
				}
			}
		}
	}
	if step == h {
		lastParity(hi, lo, d, h-1)
	}
}

// At entry old=z_0 and cur contains the partners along axis one.
// Each interior iteration costs three additions per two high vertices.
// The output half containing z_k depends on the number of swaps.
func overlapParity(old, cur []int64, d int64) {
	h := len(old)
	for i, x := range old {
		cur[i] += x
	}
	for step := 1; step < h; step *= 2 {
		for start := 0; start < h; start += 2 * step {
			end := start + step
			if d == 1 {
				for i := start; i < end; i++ {
					j := i + step
					a, b := old[i], old[j]
					s := cur[i] + cur[j]
					old[i], old[j] = s+b, s+a
				}
			} else {
				for i := start; i < end; i++ {
					j := i + step
					a, b := old[i], old[j]
					s := cur[i] + cur[j]
					old[i], old[j] = s+d*b, s+d*a
				}
			}
		}
		old, cur = cur, old
	}
	if d == 1 {
		for i, z := range cur {
			old[i] += z
		}
	} else {
		for i, z := range cur {
			old[i] = z + d*old[i]
		}
	}
}
