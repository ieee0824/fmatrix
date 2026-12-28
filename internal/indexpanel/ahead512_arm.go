//go:build arm.6 && armprobe && positionprobe && pairs512probe && arborprobe && !purego

package indexpanel

// Reads the same private stream as pairsSerialARM. Every selector is
// exactly one aligned halfword, even if the row has no successor.
//
//go:noescape
func pairsAhead512ARM(dst *int32, src *byte, table *uint32, size int)
