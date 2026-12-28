//go:build arm.6 && armprobe && emitprobe && reclaimprobe && pairs512probe && arborprobe && !purego

package indexpanel

// emitHalfARM scans one internally packed C stage. src is halfword aligned,
// size is even and groups is in 1..255. The two return values count consumed
// bytes, excluding any subsequent inter-stage alignment. An invalid width
// returns (0, 0). Other fields must be validated by the caller.
//
//go:noescape
func emitHalfARM(dst *int32, src *byte, table *uint32, size, groups int) (lo, hi int)
