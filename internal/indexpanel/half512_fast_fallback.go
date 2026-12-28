//go:build !armprobe || ((purego || !arm.6) && positionprobe && pairs512probe && threadprobe && reedprobe && ribbonprobe && sproutprobe && quadsprobe && tilesprobe && biasprobe && arborprobe && turnsprobe && alternatingprobe && octetprobe && rotorprobe && twinsprobe)

package indexpanel

func (s *halfFast512Tile) stage(dst []byte, terms, first, rows int) int {
	return s.stageGo(dst, terms, first, rows)
}

func (s *halfFast512Tile) order(n int) {
	s.orderGo(n)
}

func halfFast512Wide(dst, src []byte, rows []uint32) {
	halfFast512WideGo(dst, src, rows)
}
