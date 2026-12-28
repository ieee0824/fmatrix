//go:build arm.6 && armprobe && !purego && positionprobe && pairs512probe && threadprobe && reedprobe && ribbonprobe && sproutprobe && quadsprobe && tilesprobe && biasprobe && arborprobe && turnsprobe && alternatingprobe && octetprobe && rotorprobe && twinsprobe

package indexpanel

import "unsafe"

// All arguments follow from the checked row counts. The destination
// of fastWords is exactly the size returned by fastMeasure. fastPlace
// reads aligned words from disjoint storage and may process all-zero
// rows with a zero-length (therefore never referenced) word stream.

//go:noescape
func batch512FastMeasureARM(s *batch512Tile, first, rows int) (size, terms int)

//go:noescape
func batch512FastWordsARM(s *batch512Tile, dst *byte, size, first, end int)

//go:noescape
func batch512FastPlaceARM(s *batch512Tile, dst, src *byte, size, first, end int)

func (s *batch512Tile) fastMeasure(first, rows int) (int, int) {
	return batch512FastMeasureARM(s, first, rows)
}

func (s *batch512Tile) fastWords(dst []byte, first, rows int) {
	batch512FastWordsARM(s, &dst[0], len(dst), first, first+rows)
}

func (s *batch512Tile) fastPlace(dst, src []byte, first, end int) {
	batch512FastPlaceARM(s, unsafe.SliceData(dst), unsafe.SliceData(src), len(src), first, end)
}
