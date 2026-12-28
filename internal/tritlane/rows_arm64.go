//go:build arm64 && !purego

package tritlane

import "golang.org/x/sys/cpu"

//go:noescape
func tilePackNEON(dst *byte, a *int8, m int) bool

//go:noescape
func tileDot(dst *int32, a *byte, b *int8, m int)

func encodeTiles(dst []byte, a []int8, m int) bool {
	if cpu.ARM64.HasASIMD {
		return tilePackNEON(&dst[0], &a[0], m)
	}
	return encodeTilesGo(dst, a, m)
}

func multiplyTiles(dst []int32, a []byte, b []int8, m int) {
	if cpu.ARM64.HasASIMDDP {
		tileDot(&dst[0], &a[0], &b[0], m)
		return
	}
	multiplyTilesGo(dst, a, b, m)
}
