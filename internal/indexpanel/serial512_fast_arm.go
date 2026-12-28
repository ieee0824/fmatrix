//go:build arm.6 && armprobe && !purego && positionprobe && pairs512probe && threadprobe && reedprobe && ribbonprobe && sproutprobe && quadsprobe && tilesprobe && biasprobe && arborprobe && turnsprobe && alternatingprobe && octetprobe && rotorprobe && twinsprobe

package indexpanel

// The caller reserves n header bytes above room and aligns dst to 2 B.
// tail points at the last byte, including for a block of empty rows.
//
//go:noescape
func serialFastEmit512ARM(b *batch512Block, dst, tail *byte, room, n int) (written int)

func (b *batch512Block) serialFastEmit(dst []byte, room, n int) int {
	return serialFastEmit512ARM(b, &dst[0], &dst[len(dst)-1], room, n)
}
