//go:build !armprobe || (armprobe && (purego || !arm.6) && pairs512probe && threadprobe && reedprobe && ribbonprobe && sproutprobe && quadsprobe && tilesprobe && biasprobe && arborprobe && turnsprobe && alternatingprobe && octetprobe && rotorprobe && twinsprobe)

package indexpanel

func (b *batch512Block) extras(extra []byte) { b.extrasGo(extra) }
