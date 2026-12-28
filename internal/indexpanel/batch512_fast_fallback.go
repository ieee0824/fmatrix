//go:build !armprobe || (armprobe && (purego || !arm.6) && positionprobe && pairs512probe && threadprobe && reedprobe && ribbonprobe && sproutprobe && quadsprobe && tilesprobe && biasprobe && arborprobe && turnsprobe && alternatingprobe && octetprobe && rotorprobe && twinsprobe)

package indexpanel

func (s *batch512Tile) fastMeasure(first, rows int) (int, int) {
	return s.fastMeasureGo(first, rows)
}

func (s *batch512Tile) fastWords(dst []byte, first, rows int) {
	s.fastWordsGo(dst, first, rows)
}

func (s *batch512Tile) fastPlace(dst, src []byte, first, end int) {
	s.fastPlaceGo(dst, src, first, end)
}
