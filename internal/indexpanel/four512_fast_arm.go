//go:build arm.6 && armprobe && !purego && reclaimprobe && pairs512probe && threadprobe && reedprobe && ribbonprobe && sproutprobe && quadsprobe && tilesprobe && biasprobe && arborprobe && turnsprobe && alternatingprobe && octetprobe && rotorprobe && twinsprobe

package indexpanel

import "unsafe"

//go:noescape
func fourFast512ScatterARM(b *sproutBlock, limit int)

func (b *sproutBlock) fourScatter(last int) {
	limit := (last + 3) &^ 3
	clear(b.mask[last:limit])
	fourFast512ScatterARM(b, limit)
}

//go:noescape
func fourFast512StageARM(s *fourFast512Tile, dst *byte, capacity, used, first, rows int) (size, terms int)

func (s *fourFast512Tile) stage(dst []byte, used, first, rows int) (int, int) {
	return fourFast512StageARM(s, unsafe.SliceData(dst), len(dst), used, first, rows)
}

//go:noescape
func fourFast512PlaceARM(s *fourFast512Tile, dst, src *byte, size, first, end int)

func (s *fourFast512Tile) place(dst, src []byte, first, end int) {
	fourFast512PlaceARM(s, unsafe.SliceData(dst), unsafe.SliceData(src), len(src), first, end)
}
