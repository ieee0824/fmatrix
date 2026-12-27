package pascaltable

import "math/bits"

// Linear returns a point minimizing wordPrice*Words + runPrice*Runs.
// Break ties in favor of smaller tables. This only visits supported
// points; use Frontier when the caller requires a hard budget.
// A zero Point indicates invalid input. No product of two uint64 costs
// is rounded or allowed to wrap.
func Linear(n, k int, wordPrice, runPrice uint64) Point {
	if n < 1 || n > 63 || k < 0 || k > n {
		return Point{}
	}
	a := min(k, n-k)
	b := n - a
	p := Point{Words: 1, Runs: choose(n, a)}
	for i := 1; i <= a; i++ {
		prev := uint64(0)
		for j := i; j <= b; j++ {
			z := choose(i+j-1, i)
			cost := z - prev
			count := occurrences(n, a, i, j)
			ph, pl := bits.Mul64(wordPrice, cost)
			bh, bl := bits.Mul64(runPrice, count)
			// Costs are nondecreasing, benefits nonincreasing, in
			// either coordinate. Only take strictly profitable cells.
			if ph > bh || ph == bh && pl >= bl {
				break
			}
			p.End[i] = uint8(j)
			p.Words += cost
			p.Runs -= count
			prev = z
		}
		if p.End[i] == 0 {
			break
		}
	}
	return p
}
