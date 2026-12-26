//go:build armprobe && repairprobe

package indexpanel

import "math"

// The guest never starts the OS runtime or its randomized map seed.
// A deterministic open-addressed table is needed for conversion only.
// Its length is a power of two and it always has an empty key.
type repairKeys struct {
	keys  []uint64
	ids   []uint16
	count uint16
}

func newRepairKeys(limit int) repairKeys {
	n := 2
	for n < 2*min(limit, math.MaxUint16) {
		n *= 2
	}
	return repairKeys{keys: make([]uint64, n), ids: make([]uint16, n)}
}

func (c *repairKeys) intern(sum uint64) (uint16, bool) {
	mask := len(c.keys) - 1
	i := int(sum*0x9e3779b97f4a7c15>>32) & mask
	for c.keys[i] != 0 {
		if c.keys[i] == sum {
			return c.ids[i], false
		}
		i = (i + 1) & mask
	}
	if c.count == math.MaxUint16 {
		return 0, false
	}
	c.count++
	c.keys[i], c.ids[i] = sum, c.count
	return c.count, true
}
