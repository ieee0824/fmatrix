//go:build arm.6 && armprobe && reclaimprobe && pairs512probe && arborprobe && !purego

package indexpanel

// The P4 header and 256-position table are unchanged. Widths 1
// and 2 use one low word each in the same layout as pairsTopARM.
//
//go:noescape
func pairsFourTopARM(dst *int32, src *byte, table *uint32, size int)
