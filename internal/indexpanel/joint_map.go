//go:build !armprobe && !jointbounded

package indexpanel

// The host uses Go's general-purpose maps. The freestanding ARM guest
// supplies the same two dictionaries without the runtime map services.
type jointFrequency map[jointKey]int
type jointLookup map[jointKey]byte

func newJointFrequency(_ int) jointFrequency  { return make(jointFrequency) }
func (f jointFrequency) add(k jointKey)       { f[k]++ }
func (f jointFrequency) count(k jointKey) int { return f[k] }
func (f jointFrequency) empty() bool          { return len(f) == 0 }
func (f jointFrequency) keys() []jointKey {
	keys := make([]jointKey, 0, len(f))
	for k := range f {
		keys = append(keys, k)
	}
	return keys
}

func newJointLookup(keys []jointKey) jointLookup {
	index := make(jointLookup, len(keys))
	for i, key := range keys {
		index[key] = byte(i)
	}
	return index
}

func (x jointLookup) lookup(k jointKey) (byte, bool) {
	v, ok := x[k]
	return v, ok
}
func (x jointLookup) size() int { return len(x) }
