//go:build benchcontrol

package blockquant

// SeparateSort builds the same tree and uses the same chord solver,
// sorting every nontrivial interval independently for comparison.
func SeparateSort(x []float32, m, k, minimum, budget int) (*Plan, error) {
	a, err := analyze(x, m, k, minimum, budget, Chord, false)
	if err != nil {
		return nil, err
	}
	return a.AtMost(budget)
}
