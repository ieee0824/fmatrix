//go:build (!armprobe || elevenprobe) && (!arm64 || purego || armprobe)

package indexpanel

func localTile(dst []uint32, cols []byte, h *localRanks) bool {
	n := len(cols) / 16
	if !validColumns(cols, n, 128, 16) {
		return false
	}
	for i := range n {
		row := (*[16]byte)(cols[16*i : 16*i+16])
		short, long := localEdges(h.masks(row))
		h.encode((*[3]uint32)(dst[3*i:3*i+3]), row, short|long<<16)
	}
	return true
}
