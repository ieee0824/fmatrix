//go:build arm.6 && armprobe && positionprobe && pairs512probe && !purego

package indexpanel

// Same internal, aligned P4 stream and origin-first 256-entry right table
// as pairsFourARM. Only the instruction schedule of t >= 4 differs.
//
//go:noescape
func pairsRotateARM(dst *int32, src *byte, table *uint32, size int)
