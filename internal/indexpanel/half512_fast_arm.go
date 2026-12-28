//go:build arm.6 && armprobe && !purego && positionprobe && pairs512probe && threadprobe && reedprobe && ribbonprobe && sproutprobe && quadsprobe && tilesprobe && biasprobe && arborprobe && turnsprobe && alternatingprobe && octetprobe && rotorprobe && twinsprobe

package indexpanel

import "unsafe"

//go:noescape
func halfFast512StageARM(s *halfFast512Tile, dst *byte, size, terms, first, rows int) (total int)

//go:noescape
func halfFast512OrderARM(s *halfFast512Tile, n int)

func (s *halfFast512Tile) stage(dst []byte, terms, first, rows int) int {
	return halfFast512StageARM(s, unsafe.SliceData(dst), len(dst), terms, first, rows)
}

func (s *halfFast512Tile) order(n int) {
	halfFast512OrderARM(s, n)
}

// Both buffers are indexed from their exclusive ends. If they alias
// then the source rows are already sorted and cover the low half.
//
//go:noescape
func halfFast512WideARM(dst, src *byte, rows *uint32, terms, n int)

func halfFast512Wide(dst, src []byte, rows []uint32) {
	halfFast512WideARM(&dst[0], &src[0], &rows[0], len(src), len(rows))
}
