//go:build !armprobe || (reedprobe && ribbonprobe && sproutprobe && quadsprobe && tilesprobe && biasprobe && arborprobe && turnsprobe && alternatingprobe && octetprobe && rotorprobe && twinsprobe && (purego || !arm.6))

package indexpanel

func (b *sproutBlock) reedScatter(last int) { b.reedScatterGo(last) }

func (b *sproutBlock) reedEmitRange(dst []byte, first, n int) (int, int, int) {
	return b.reedEmitRangeGo(dst, first, n)
}
