// Package rowspace identifies the set of words of an affine binary
// dictionary from a permuted table. Repeated observations, missing words,
// extra or replaced rows, flipped bits and marked erasures are allowed.
// The individual original rows need not be identifiable.
//
// See docs/ERASED_DICTIONARY.md for the model and the sharp worst-case
// limits. This is a reference algorithm, separate from the product kernels.
package rowspace

import (
	"errors"
	"math/bits"
)

var (
	ErrInput        = errors.New("rowspace: bad dimensions, bounds or observations")
	ErrUncertain    = errors.New("rowspace: the bounds do not guarantee a unique dictionary for every input")
	ErrInconsistent = errors.New("rowspace: observations contradict the promised model")
)

// Column bounds visible flips and explicitly erased cells in one column.
// Both are upper bounds. The erasure marker is -1.
type Column struct{ Flips, Erased int }

// Bounds describes unknown originals from an affine space of dimension
// Rank, including at least 2^Rank - Missing distinct words. Multiplicities
// and the order of rows are arbitrary. An inserted row is extra, and a
// replacement consumes an original row. Every column needs an entry.
type Bounds struct {
	Rank, Missing, Replaced, Inserted int
	Columns                           []Column
}

// Guarantee describes how to identify the dictionary if a compatible
// explanation exists. None means that some pair of dictionaries admits
// identical observations, not that this particular input is ambiguous.
type Guarantee uint8

const (
	None         Guarantee = iota
	CompleteRows           // Ignore erasures separately for each projection.
	Parity                 // Every word occurs once. Combine linked rows by XOR.
	Repetitions            // Exact budget tie with all words present and extra copies.
)

// Class depends only on the bounds and the final number of rows n. It
// does not examine the bits. Ranks must leave room for 4*2^Rank-1 in int.
func (b Bounds) Class(n int) (Guarantee, error) {
	r := b.Rank
	if r < 1 || r > bits.UintSize-3 || r >= len(b.Columns) ||
		b.Missing < 0 || b.Missing > 1<<r || b.Replaced < 0 || b.Inserted < 0 ||
		n < 1 || n < (1<<r)-b.Missing {
		return None, ErrInput
	}
	m := 1 << (r - 1)
	// The tests only compare totals with m and m+1. Cap each input
	// before adding, including invalidly large-looking but legal limits.
	lim := m + 1
	top := make([]int, r)
	all := 0
	for _, z := range b.Columns {
		if z.Flips < 0 || z.Erased < 0 {
			return None, ErrInput
		}
		x := min(lim, 2*min(lim, z.Flips)+min(lim, z.Erased))
		all = min(lim, all+x)
		for i := 0; i < r && x > 0; i++ {
			if x > top[i] {
				top[i], x = x, top[i]
			}
		}
	}
	cost, even := 0, 0
	for _, x := range top {
		cost = min(lim, cost+x)
		even = min(lim, even+(x&^1))
	}
	u := b.extra(n)
	if b.Missing >= m || b.Replaced >= m || u >= m {
		return None, nil
	}
	w := b.Missing + 2*b.Replaced + u
	if w+cost < m {
		return CompleteRows, nil
	}
	if w != 0 || r == 1 || even >= m {
		return None, nil
	}
	if n == 2*m {
		return Parity, nil
	}
	if all == m {
		return Repetitions, nil
	}
	return None, nil
}

func (b Bounds) extra(n int) int { return min(b.Inserted, n-((1<<b.Rank)-b.Missing)) }
