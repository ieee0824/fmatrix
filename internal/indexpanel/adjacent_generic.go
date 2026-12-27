//go:build !armprobe && (purego || !arm64)

package indexpanel

func vectorAdjacent(dst []uint32, cols []byte) bool   { return plainAdjacent(dst, cols) }
func adjacentRows(*int32, *uint32, *uint32, int, int) { panic("no adjacent kernel") }
