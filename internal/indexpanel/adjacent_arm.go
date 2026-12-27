//go:build arm.6 && armprobe && adjacentprobe && !purego

package indexpanel

// ARM1176 has no NEON. Build from the same sorted positions with Go.
func vectorAdjacent(dst []uint32, cols []byte) bool { return plainAdjacent(dst, cols) }

//go:noescape
func adjacentRows(dst *int32, codes, table *uint32, rows, schedule int)
