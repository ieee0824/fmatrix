//go:build !purego && !armprobe

package indexpanel

func localTile(dst []uint32, cols []byte, h *localRanks) bool {
	return localCodes(&dst[0], &cols[0], &h.label[0], &h.bias[0], len(cols)/16)
}
