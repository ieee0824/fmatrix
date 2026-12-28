//go:build !arm64 || purego

package tritlane

func encodeTiles(dst []byte, a []int8, m int) bool         { return encodeTilesGo(dst, a, m) }
func multiplyTiles(dst []int32, a []byte, b []int8, m int) { multiplyTilesGo(dst, a, b, m) }
