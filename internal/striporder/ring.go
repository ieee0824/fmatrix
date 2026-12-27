package striporder

import "math/bits"

// A row of Pascal coefficients is indexed by the number of positions.
// C(16,8)=12870, so uint16 covers the complete table and its zero entries.
var choose = func() (c [maxGroups + 1][maxGroups + 1]uint16) {
	c[0][0] = 1
	for n := 1; n <= maxGroups; n++ {
		c[n][0] = 1
		for k := 1; k <= n; k++ {
			c[n][k] = c[n-1][k] + c[n-1][k-1]
		}
	}
	return
}()

func ringSize(n int) int {
	width := 0
	for i := range n {
		width += int(choose[i][i/2])
	}
	return width
}

// Traverse by increasing cardinality, then decreasing numeric mask. The
// maximum distance to a parent in this order is the bandwidth of the cube.
// At a tie at exactly that distance, read before overwriting the cell.
func ringEndpoint(q []int, step int, work []byte) (int, int) {
	n := len(q)
	width := ringSize(n)
	work[0] = 0
	base := 0
	full := (1 << n) - 1
	for k := 1; k <= n; k++ {
		negatives := (1 << (n - k)) - 1
		count := int(choose[n][k])
		next := base + width - count
		if next >= width {
			next -= width
		}
		for rank := count - 1; rank >= 0; rank-- {
			mask := full ^ negatives
			end, last := limit+1, -1
			// Delete the current largest remaining bit. Remove its
			// ordinary term C(i,j), then keep it at the lower rank j-1
			// before deleting the next bit. Exactly k parents are read.
			pos := rank
			for j := k; j > 0; j-- {
				i := bits.Len(uint(mask)) - 1
				pos -= int(choose[i][j])
				at := base + pos
				if at >= width {
					at -= width
				}
				y := work[at]
				if y != 255 && int(y)+q[i] <= limit && int(y)+q[i] <= end {
					end, last = int(y)+q[i], i
				}
				pos += int(choose[i][j-1])
				mask ^= 1 << i
			}
			if k == n {
				if last < 0 {
					return 0, -1
				}
				return (n-1)*step + end, last
			}
			at := next + rank
			if at >= width {
				at -= width
			}
			if last < 0 {
				work[at] = 255
			} else {
				work[at] = byte(max(0, end-step))
			}
			if rank > 0 {
				// Next complement of the same population count.
				u := negatives & -negatives
				v := negatives + u
				negatives = v | ((v ^ negatives) >> (2 + bits.TrailingZeros(uint(u))))
			}
		}
		base = next
	}
	panic("empty subset")
}

// SolveRing computes the same two optima and deterministic ties as Solve.
// It uses at most 13,495 byte cells plus a shared 578-byte binomial table.
func SolveRing(q []int) (narrow, short, quick Plan, ok bool) {
	return solve(q, ringSize, ringEndpoint)
}
