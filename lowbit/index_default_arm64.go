//go:build !benchcontrol && !purego

package lowbit

// In normal builds only the word-rank implementation is linked.
func (d *indexCursor) referenceRank(out []int8) bool { return false }
