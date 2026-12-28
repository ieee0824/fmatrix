//go:build !armprobe || (armprobe && (purego || !arm.6) && reclaimprobe && pairs512probe && threadprobe && reedprobe && ribbonprobe && sproutprobe && quadsprobe && tilesprobe && biasprobe && arborprobe && turnsprobe && alternatingprobe && octetprobe && rotorprobe && twinsprobe)

package indexpanel

func (b *sproutBlock) reclaimMasks(program []byte) bool {
	return b.reclaimConflictsGo(program) == 0
}
