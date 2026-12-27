//go:build !armprobe

package indexpanel

import "math"

type repairKeys map[uint64]uint16

func newRepairKeys(_ int) repairKeys {
	return make(repairKeys)
}

// Only nonzero discrepancies reach here. Zero as a result means full.
func (c repairKeys) intern(sum uint64) (uint16, bool) {
	if id := c[sum]; id != 0 {
		return id, false
	}
	if len(c) >= math.MaxUint16 {
		return 0, false
	}
	id := uint16(len(c) + 1)
	c[sum] = id
	return id, true
}
