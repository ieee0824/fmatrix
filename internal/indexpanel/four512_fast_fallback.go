//go:build !armprobe || ((purego || !arm.6) && reclaimprobe && pairs512probe && threadprobe && reedprobe && ribbonprobe && sproutprobe && quadsprobe && tilesprobe && biasprobe && arborprobe && turnsprobe && alternatingprobe && octetprobe && rotorprobe && twinsprobe)

package indexpanel

func (b *sproutBlock) fourScatter(last int) {
	b.fourScatterGo(last)
}

func (s *fourFast512Tile) stage(dst []byte, used, first, rows int) (int, int) {
	return s.stageGo(dst, used, first, rows)
}

func (s *fourFast512Tile) place(dst, src []byte, first, end int) {
	s.placeGo(dst, src, first, end)
}
