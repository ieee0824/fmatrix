//go:build arm.6 && armprobe && emitprobe && reclaimprobe && pairs512probe && arborprobe && !purego

package indexpanel

// emitFourARM consumes the two ends of one validated stage. The intervening
// bytes belong to later stages. src is word aligned and size is even. Table
// position 0 is the common origin and positions 1..255 are positive selectors.
// Each of the 1..255 groups contains 1..256 rows and absolute output indices.
//
//go:noescape
func emitFourARM(dst *int32, src *byte, table *uint32, size, groups int) (lo, hi int)
