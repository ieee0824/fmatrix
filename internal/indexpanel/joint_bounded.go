//go:build (armprobe && jointprobe) || jointbounded

package indexpanel

import "math/bits"

// Scratch for the packer only. Guest runs use at most 4,096 sampled
// halves per dictionary. Slots at load <= 1/2 and linear probing need
// no allocation after construction. Zero means absent, including for
// the all-zero key and for code 0. No key is deleted.
type jointSlot struct {
	key jointKey
	n   int
}
type jointFrequency struct {
	slots []jointSlot
	used  *int
}
type jointLookup struct{ jointFrequency }

func newJointFrequency(n int) jointFrequency {
	return jointFrequency{make([]jointSlot, 1<<bits.Len(uint(2*n-1))), new(int)}
}

func (f jointFrequency) slot(k jointKey) *jointSlot {
	h := uint32(2166136261)
	for _, v := range k {
		h = (h ^ uint32(v)) * 16777619
	}
	mask := len(f.slots) - 1
	for i := int(h^(h>>16)) & mask; ; i = (i + 1) & mask {
		p := &f.slots[i]
		if p.n == 0 || p.key == k {
			return p
		}
	}
}

func (f jointFrequency) add(k jointKey) {
	p := f.slot(k)
	if p.n == 0 {
		*f.used++
		p.key = k
	}
	p.n++
}

func (f jointFrequency) count(k jointKey) int { return f.slot(k).n }
func (f jointFrequency) empty() bool          { return *f.used == 0 }
func (f jointFrequency) keys() []jointKey {
	keys := make([]jointKey, 0, *f.used)
	for _, p := range f.slots {
		if p.n > 0 {
			keys = append(keys, p.key)
		}
	}
	return keys
}

func newJointLookup(keys []jointKey) jointLookup {
	f := newJointFrequency(len(keys))
	for i, key := range keys {
		*f.slot(key) = jointSlot{key, i + 1}
	}
	*f.used = len(keys)
	return jointLookup{f}
}

func (x jointLookup) lookup(k jointKey) (byte, bool) {
	n := x.count(k)
	if n == 0 {
		return 0, false
	}
	return byte(n - 1), true
}
func (x jointLookup) size() int { return *x.used }
