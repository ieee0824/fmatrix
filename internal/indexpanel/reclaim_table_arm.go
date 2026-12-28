//go:build arm.6 && armprobe && reclaimprobe && pairs512probe && !purego

package indexpanel

// w points at the 8-byte-aligned origin of a 256-position table.
// The caller supplies n > 0 valid (x,y,z) instructions in disjoint
// storage. Each byte is a physical position in 1..255. The two inputs
// are both read before replacing z, which may be x or y.
//
//go:noescape
func reclaimTableARM(w *uint32, program *byte, n int)
