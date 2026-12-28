//go:build !armprobe || (tilesprobe && (purego || !arm.6))

package indexpanel

func tileEncode(rows []byte, d *[32]uint32, out []byte, scalar bool) int {
	return tileEncodeGo(rows, d, out, scalar)
}

func (*Tiles) tilesNative([]int32, []int8, []uint32) bool { return false }
