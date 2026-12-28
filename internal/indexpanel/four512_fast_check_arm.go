//go:build !zeroprobe && arm.6 && armprobe && !purego && reclaimprobe && pairs512probe && threadprobe && reedprobe && ribbonprobe && sproutprobe && quadsprobe && tilesprobe && biasprobe && arborprobe && turnsprobe && alternatingprobe && octetprobe && rotorprobe && twinsprobe

package indexpanel

import "unsafe"

var fourFast512Checked bool

// CheckFourFast512ARM covers all 129 widths, unaligned group sizes,
// stale padding, both ends of the ID range and the n-1=255 tag.
func CheckFourFast512ARM() bool {
	if fourFast512Checked {
		return true
	}
	var s, ref fourFast512Tile
	if !CheckReclaimMasksARM() || unsafe.Offsetof(s.b) != 0 ||
		unsafe.Offsetof(s.b.mask) != 0 || unsafe.Offsetof(s.b.cursor) != 1024 ||
		unsafe.Offsetof(s.b.row) != 1152 || unsafe.Offsetof(s.width) != 5248 ||
		unsafe.Offsetof(s.slot) != 5504 || unsafe.Offsetof(s.bin) != 6016 ||
		unsafe.Sizeof(s.bin[0]) != 6 || unsafe.Offsetof(s.bin[0].front) != 2 ||
		unsafe.Offsetof(s.bin[0].back) != 4 {
		return false
	}
	const size = 2 * 32 * 128
	var buf struct {
		align     uint32
		got, want [size + 8]byte
	}
	for trial, n := range [...]int{1, 2, 3, 31, 32, 32, 32, 32, 32, 33, 255, 256, 256, 256} {
		for _, capacity := range [...]int{0, 20, size} {
			clear(s.bin[:])
			ref = s
			for i := range buf.got {
				buf.got[i], buf.want[i] = 0xa7, 0xa7
			}
			dst, gold := buf.got[4:4+capacity], buf.want[4:4+capacity]
			used := 0
			for first := 0; first < n; first += 32 {
				rows := min(32, n-first)
				last := 255 - trial%4
				clear(s.b.mask[:last])
				for j := last; j < 256; j++ {
					s.b.mask[j] = ^uint32(0)
				}
				for i := range rows {
					w := (first + 7*i + trial) % 16
					switch trial {
					case 4, 5, 6, 7:
						w = (trial-4)*32 + i
					case 8:
						w = 128
					case 11:
						w = 2
						if first+i == 255 {
							w = 1
						}
					case 12:
						w = 3
					case 13:
						w = 0
					}
					for j := range w {
						s.b.mask[(last-1+j+first+i)%last] |= 1 << i
					}
				}
				ref.b = s.b
				clear(ref.b.mask[last : (last+3)&^3])
				ref.b.fourScatterGo(last)
				s.b.fourScatter(last)
				if s.b != ref.b {
					return false
				}
				b, t := ref.stageGo(gold, used, first, rows)
				if l, u := s.stage(dst, used, first, rows); l != b || u != t || s != ref || buf.got != buf.want {
					return false
				}
				used = b
			}
			if s.layout() != ref.layout() || s != ref {
				return false
			}
			if capacity != size {
				continue
			}
			if used > capacity/2 {
				return false
			}
			first, at := 0, capacity
			for first < n {
				end := min(n, first+41)
				start := at
				for i := first; i < end; i++ {
					start -= 4 * s.words(i)
				}
				s.place(dst[:used], dst[start:at], first, end)
				ref.placeGo(gold[:used], gold[start:at], first, end)
				if s != ref || buf.got != buf.want {
					return false
				}
				first, at = end, start
			}
		}
	}
	fourFast512Checked = true
	return true
}
