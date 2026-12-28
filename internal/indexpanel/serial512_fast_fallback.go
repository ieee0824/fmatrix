//go:build !armprobe || ((purego || !arm.6) && positionprobe && pairs512probe && threadprobe && reedprobe && ribbonprobe && sproutprobe && quadsprobe && tilesprobe && biasprobe && arborprobe && turnsprobe && alternatingprobe && octetprobe && rotorprobe && twinsprobe)

package indexpanel

func (b *batch512Block) serialFastEmit(dst []byte, room, n int) int {
	return b.serialFastEmitGo(dst, room, n)
}
