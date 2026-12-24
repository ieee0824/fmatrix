// Package bands groups consecutive rows for matrix-vector products.
// A band reads just the union of the nonzero columns of its rows.
package bands

import (
	"errors"
	"math"
)

var (
	ErrShape = errors.New("bands: invalid shape or width")
	ErrCost  = errors.New("bands: negative cost or aggregate cost overflows int64")
)

// Cost prices each band as Open + (Gather + Rows*Cell) * Blocks.
// Blocks is the number of occupied columns rounded up in units of Width.
// All costs must be nonnegative. Empty bands pay Open.
type Cost struct {
	Width              int
	Open, Gather, Cell int64
}

// Segment ends immediately before row End. Its first row is the End of
// the preceding segment, or zero for the first.
type Segment struct {
	End, Blocks int
}

type node struct {
	newer, older, columns int32
}

// advance moves all columns in the new row to the head of a list of
// distinct last-use rows, maintained from newest to oldest. Each removal
// costs constant time and no row with zero columns stays on the list.
func advance(counts []node, last []int32, head, i int32, row []int8) int32 {
	n := int32(0)
	for j, v := range row {
		if v == 0 {
			continue
		}
		n++
		h := last[j]
		last[j] = i
		if h == 0 {
			continue
		}
		q := &counts[h]
		q.columns--
		if q.columns != 0 {
			continue
		}
		if q.newer == 0 {
			head = q.older
		} else {
			counts[q.newer].older = q.older
		}
		if q.older != 0 {
			counts[q.older].newer = q.newer
		}
	}
	if n == 0 {
		return head
	}
	counts[i] = node{older: head, columns: n}
	if head != 0 {
		counts[head].newer = i
	}
	return i
}

// Partition minimizes Cost over all partitions of m consecutive rows of
// k signed bytes. No bound on segment height is needed. There is one
// sliding minimum per possible width, including the empty width. On
// ties the last segment prefers fewer blocks, then the earlier start.
func Partition(src []int8, m, k int, c Cost) ([]Segment, int64, error) {
	if m <= 0 || k <= 0 || m >= math.MaxInt32 || k >= math.MaxInt32 || len(src)/k != m || len(src)%k != 0 || c.Width <= 0 {
		return nil, 0, ErrShape
	}
	maxBlocks := 1 + (k-1)/c.Width
	widths := maxBlocks + 1
	if m > math.MaxInt/4/widths || m >= math.MaxInt/16 || k > math.MaxInt/4 {
		return nil, 0, ErrShape
	}
	limit := int64(math.MaxInt64) / int64(m)
	if c.Open < 0 || c.Gather < 0 || c.Cell < 0 || c.Open > limit ||
		c.Gather > (limit-c.Open)/int64(maxBlocks) ||
		c.Cell > (limit-c.Open)/int64(maxBlocks)-c.Gather {
		return nil, 0, ErrCost
	}
	last := make([]int32, k)
	hist := make([]node, m+1)
	dp := make([]int64, m+1)
	path := make([]Segment, m+1)
	type queue struct{ lo, hi int }
	bounds := make([]queue, widths)
	starts := make([]int32, m*widths)
	var head int32
	for i := 1; i <= m; i++ {
		head = advance(hist, last, head, int32(i), src[(i-1)*k:i*k])
		// A prefix of the newest columns fits. The next last-use row
		// is the minimum feasible number of rows to leave to the left.
		first := head
		n := 0
		var best int64
		var choice Segment
		found := false
		for w := range widths {
			capacity := k
			if w < maxBlocks {
				capacity = w * c.Width
			}
			for first != 0 && n+int(hist[first].columns) <= capacity {
				n += int(hist[first].columns)
				first = hist[first].older
			}
			q := &bounds[w]
			if first == int32(i) {
				q.lo, q.hi = 0, 0
				continue
			}
			keys := starts[w*m : (w+1)*m]
			for q.lo < q.hi && keys[q.lo] < first {
				q.lo++
			}
			slope := int64(w) * c.Cell
			key := dp[i-1] - int64(i-1)*slope
			for q.lo < q.hi {
				j := keys[q.hi-1]
				if dp[j]-int64(j)*slope <= key {
					break
				}
				q.hi--
			}
			keys[q.hi] = int32(i - 1)
			q.hi++
			j := int(keys[q.lo])
			candidate := dp[j] + c.Open + int64(w)*c.Gather + int64(i-j)*slope
			if !found || candidate < best {
				best, choice, found = candidate, Segment{End: j, Blocks: w}, true
			}
		}
		dp[i], path[i] = best, choice
	}
	count := 0
	for i := m; i > 0; i = path[i].End {
		count++
	}
	out := make([]Segment, count)
	for i := m; i > 0; i = path[i].End {
		count--
		out[count] = Segment{End: i, Blocks: path[i].Blocks}
	}
	return out, dp[m], nil
}
