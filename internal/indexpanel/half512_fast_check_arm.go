//go:build !zeroprobe && arm.6 && armprobe && !purego && positionprobe && pairs512probe && threadprobe && reedprobe && ribbonprobe && sproutprobe && quadsprobe && tilesprobe && biasprobe && arborprobe && turnsprobe && alternatingprobe && octetprobe && rotorprobe && twinsprobe

package indexpanel

import "unsafe"

var halfFast512Checked bool

// CheckHalfFast512ARM compares staging, stable placement, and backwards
// widening with the Go implementations. Include aliasing, short capacity,
// both ID extremes, and the n-1=255 byte on a whole tile.
func CheckHalfFast512ARM() bool {
	if halfFast512Checked {
		return true
	}
	var s, ref halfFast512Tile
	if !CheckBatch512ARM() || unsafe.Offsetof(s.b) != 0 || unsafe.Offsetof(s.desc) != 5280 ||
		unsafe.Offsetof(s.bin) != 6304 || unsafe.Offsetof(s.tail) != 7078 ||
		unsafe.Sizeof(s.bin[0]) != 6 || unsafe.Offsetof(s.bin[0].front) != 2 ||
		unsafe.Offsetof(s.bin[0].back) != 4 {
		return false
	}
	const size = 3 * 32 * 128
	var buf struct {
		align     uint32
		got, want [size + 8]byte
	}
	for trial, n := range [...]int{1, 2, 3, 31, 32, 32, 32, 32, 32, 32, 33, 255, 256, 256} {
		for _, capacity := range [...]int{0, 19, size} {
			clear(s.bin[:])
			ref = s
			for i := range buf.got {
				buf.got[i], buf.want[i] = 0x79, 0x79
			}
			dst, gold := buf.got[4:4+capacity], buf.want[4:4+capacity]
			count := 0
			for first := 0; first < n; first += 32 {
				rows := min(32, n-first)
				for i := range rows {
					old, high := i%7, (first+3*i+trial)%8
					switch trial {
					case 3, 4:
						old, high = 128, 0
					case 5:
						old, high = 0, 64
					case 6, 7, 8, 9:
						old, high = (trial-6)*32+i, 0
					case 13:
						old, high = 0, 0
					}
					s.b.cursor[i], s.b.high[i] = uint32(old), byte(high)
					for j := range old {
						s.b.row[i][j] = byte(255 - old + j)
					}
					for j := range high {
						s.b.row[i][127-j] = byte(256 - high + j)
					}
				}
				ref.b = s.b
				w := ref.stageGo(gold, count, first, rows)
				if s.stage(dst, count, first, rows) != w || buf.got != buf.want ||
					s.bin != ref.bin || s.desc != ref.desc {
					return false
				}
				count = w
			}
			if s.layout() != ref.layout() {
				return false
			}
			s.order(n)
			ref.orderGo(n)
			if s.b.mask != ref.b.mask || s.bin != ref.bin || s.tail != ref.tail {
				return false
			}
			if capacity != size || count == 0 {
				continue
			}
			halfFast512WideGo(gold[:2*count], gold[size-count:], ref.b.mask[ref.bin[0].n:n])
			s.expand(dst, n, count)
			if buf.got != buf.want {
				return false
			}
			// Move the temporary bytes into the upper half only, then
			// force the in-place path. Poison the rest of the output.
			copy(dst[count:2*count], dst[size-count:])
			clear(dst[:count])
			s.expand(dst[:2*count], n, count)
			if buf.got != buf.want {
				return false
			}
		}
	}
	halfFast512Checked = true
	return true
}
