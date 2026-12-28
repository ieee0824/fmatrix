//go:build !zeroprobe && arm.6 && armprobe && !purego && positionprobe && pairs512probe && threadprobe && reedprobe && ribbonprobe && sproutprobe && quadsprobe && tilesprobe && biasprobe && arborprobe && turnsprobe && alternatingprobe && octetprobe && rotorprobe && twinsprobe

package indexpanel

import "unsafe"

var serialFast512Checked bool

// CheckSerialFast512ARM compares complete and deliberately short
// emissions, including all unused bytes in the output and a guard
// on each side. The emitter itself must never modify the source.
func CheckSerialFast512ARM() bool {
	if serialFast512Checked {
		return true
	}
	var b batch512Block
	if unsafe.Sizeof(b) != 5280 || unsafe.Offsetof(b.cursor) != 1024 ||
		unsafe.Offsetof(b.row) != 1152 || unsafe.Offsetof(b.high) != 5248 {
		return false
	}
	var buf struct {
		align     uint32
		got, want [32*257 + 24]byte
	}
	for trial := 0; trial < 5; trial++ {
		for i := range 32 {
			old, high := 0, 0
			switch trial {
			case 0:
				// Empty rows only. No low space is needed.
			case 1:
				old = 128
			case 2:
				high = 64
			case 3:
				old, high = i%5, (i*3+1)%7
			case 4:
				high = 2*i + 1
				old = 128 - 2*high
			}
			b.cursor[i], b.high[i] = uint32(old), byte(high)
			for j := range old {
				b.row[i][j] = byte(255 - old + j)
			}
			for j := range high {
				b.row[i][127-j] = byte(256 - high + j)
			}
		}
		ref := b
		for _, n := range [...]int{1, 3, 31, 32} {
			size := 0
			for i := range n {
				size += 2 * (int(b.cursor[i]) + int(b.high[i]))
			}
			for _, room := range [...]int{0, max(0, size-2), size, size + 4} {
				for _, off := range [...]int{4, 6} {
					end := off + room + n
					clear(buf.got[:])
					buf.got[off-1], buf.got[end] = 0xa5, 0x5a
					buf.want = buf.got
					got := b.serialFastEmit(buf.got[off:end], room, n)
					want := ref.serialFastEmitGo(buf.want[off:end], room, n)
					if got != want || buf.got != buf.want || b != ref ||
						(room < size && got != -1) || (room >= size && got != size) {
						return false
					}
				}
			}
		}
	}
	serialFast512Checked = true
	return true
}
