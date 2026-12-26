//go:build !armprobe && !purego

package indexpanel

import "testing"

func TestCircleTransfer(t *testing.T) {
	for path := 1; path <= 5; path++ {
		checkCircleProfiles(t, func(dst *int32, low *uint64, tags *uint16, high, table *uint32, rows int) {
			if path >= 4 {
				circleDualRows(dst, low, tags, high, table, rows, path)
				return
			}
			circleTransferRows(dst, low, tags, high, table, rows, path)
		})
		for _, m := range []int{1, 2, 7, 513, 8192} {
			cols := quotaColumns(m)
			if m == 8192 {
				cols = circleBoundary()
			}
			q, err := PackCircleTen(cols, m, 128, 16)
			if err != nil {
				t.Fatal(err)
			}
			checkNarrowProduct(t, m, cols, q.Transfer(path))
		}
	}
}
