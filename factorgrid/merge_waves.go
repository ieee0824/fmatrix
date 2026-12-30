package factorgrid

import "math/bits"

// Serialize each round in decreasing order of the number of trailing
// zero bits of the boundary. If all cuts are free on a power-of-two
// interval starting at zero this gives the completely balanced tree.
// Positive one is reserved for the irreducible intervals.
func waveBoundaries(d int, g []pairGuard) ([]int, int) {
	var order, round []int
	if len(g) == 0 {
		round = make([]int, d)
		order = make([]int, d-1)
		for i := range order {
			order[i] = i + 1
		}
	} else {
		round, order = newPeelIndex(d).rounds(g)
	}
	ids := linearOrder(len(order), func(i int) uint64 {
		k := order[i]
		return uint64(round[k])<<8 | uint64(64-bits.TrailingZeros(uint(k)))
	})
	for k := range round {
		round[k] = 1
	}
	for rank, id := range ids {
		round[order[id]] = -rank
	}
	return round, len(order)
}
