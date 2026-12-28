//go:build !zeroprobe && arm.6 && armprobe && !purego && pairs512probe && threadprobe && reedprobe && ribbonprobe && sproutprobe && quadsprobe && tilesprobe && biasprobe && arborprobe && turnsprobe && alternatingprobe && octetprobe && rotorprobe && twinsprobe

package indexpanel

import "unsafe"

var batch512Checked bool

// CheckBatch512ARM compares raw updated masks, the backwards scatter,
// and the joined slices. Deliberately use unaligned pairs and include
// the two extreme rows, the largest selector, and 64 simultaneous hits.
func CheckBatch512ARM() bool {
	if batch512Checked {
		return true
	}
	var guard struct {
		before uint32
		b      batch512Block
		after  uint32
	}
	guard.before, guard.after = 0x13572468, 0xfedcba98
	b := &guard.b
	if unsafe.Sizeof(b.sproutBlock) != 5248 || unsafe.Offsetof(b.cursor) != 1024 ||
		unsafe.Offsetof(b.row) != 1152 || unsafe.Offsetof(b.high) != 5248 {
		return false
	}
	var ref batch512Block
	var pairs [514]byte
	for _, n := range [...]int{1, 2, 3, 4, 31, 32, 63, 64, 127, 128, 255, 256} {
		extra := pairs[1 : 1+2*n]
		for trial := 0; trial < 4; trial++ {
			clear(b.mask[:])
			for i := range b.row {
				for j := range b.row[i] {
					b.row[i][j] = byte(i*17 + j*31)
				}
			}
			for j := range n {
				extra[2*j], extra[2*j+1] = 251, 252
			}
			switch trial {
			case 0: // No matches, including a previous nonempty block.
			case 1:
				for j := 0; j < 128; j++ {
					b.mask[j] = ^uint32(0)
				}
				for j := 0; j < min(n, 64); j++ {
					extra[2*j], extra[2*j+1] = byte(2*j), byte(2*j+1)
				}
			case 2:
				b.mask[127], b.mask[254] = 0x80000001, 0xffffffff
				extra[2*n-2], extra[2*n-1] = 127, 254
			case 3:
				for j := range 128 {
					b.mask[j] = 0x80000001 | 1<<uint(j&31) | 1<<uint((3*j+1)&31)
				}
				for j := range n {
					x := byte(j % 127)
					extra[2*j], extra[2*j+1] = x, x+1
				}
			}
			ref = *b
			ref.extrasGo(extra)
			b.extras(extra)
			if b.mask != ref.mask || b.high != ref.high || b.row != ref.row ||
				guard.before != 0x13572468 || guard.after != 0xfedcba98 {
				return false
			}
			for j := range 32 {
				if b.cursor[j] != uint32(b.high[j]) {
					return false
				}
			}
			b.reedScatter(255)
			ref.reedScatterGo(255)
			if b.cursor != ref.cursor {
				return false
			}
			for j := range 32 {
				if b.cursor[j]+2*uint32(b.high[j]) > 128 {
					return false
				}
				b.compact(j)
				ref.compact(j)
			}
			if b.row != ref.row || guard.before != 0x13572468 || guard.after != 0xfedcba98 {
				return false
			}
		}
	}
	batch512Checked = true
	return true
}
