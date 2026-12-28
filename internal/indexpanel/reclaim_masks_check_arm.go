//go:build !zeroprobe && arm.6 && armprobe && !purego && reclaimprobe && pairs512probe && threadprobe && reedprobe && ribbonprobe && sproutprobe && quadsprobe && tilesprobe && biasprobe && arborprobe && turnsprobe && alternatingprobe && octetprobe && rotorprobe && twinsprobe

package indexpanel

import "unsafe"

var reclaimMasksChecked bool

// Check all mask words as well as the exact rows reporting a conflict.
// In particular, a miss must inspect z and a hit must inspect z after
// both children have changed. Include both extremes and misalignment.
func CheckReclaimMasksARM() bool {
	if reclaimMasksChecked {
		return true
	}
	var guard struct {
		before uint32
		b      sproutBlock
		after  uint32
	}
	b := &guard.b
	guard.before, guard.after = 0x01234567, 0x89abcdef
	b.mask[255], b.cursor[0], b.row[31][127] = 0xfedcba98, 0x13579bdf, 0x73
	if unsafe.Offsetof(b.mask) != 0 || !b.reclaimMasks(nil) {
		return false
	}
	var raw [3*254 + 3]byte
	var ref sproutBlock
	for trial := 0; trial < 12; trial++ {
		for _, n := range [...]int{1, 2, 3, 8, 31, 32, 33, 63, 127, 128, 129, 253, 254} {
			if n == 254 && trial%3 == 2 {
				// A distinct pair of shared children reserves two slots.
				continue
			}
			clear(b.mask[:255])
			base := (trial + n) & 3
			program := raw[base : base+3*n]
			switch trial % 3 {
			case 0: // z=x, shared y
				b.mask[254] = ^uint32(0)
				for j := range n {
					program[3*j], program[3*j+1], program[3*j+2] = byte(j+1), 255, byte(j+1)
					b.mask[j] = uint32(1) << uint(j)
				}
			case 1: // z=y, shared x
				b.mask[0] = ^uint32(0)
				for j := range n {
					program[3*j], program[3*j+1], program[3*j+2] = 1, byte(255-j), byte(255-j)
					b.mask[254-j] = uint32(0x80000000) >> uint(j)
				}
			case 2: // z distinct, both children survive the first step
				b.mask[0], b.mask[1] = 0x80005555, 0x8000aaaa|1
				for j := range n {
					program[3*j], program[3*j+1], program[3*j+2] = 1, 2, byte(255-j)
				}
			}
			switch trial / 3 {
			case 1:
				clear(b.mask[:255])
				b.mask[program[len(program)-1]-1] = 0x80000001
			case 2:
				for j := range 255 {
					b.mask[j] = uint32(j*137+111) * 0x36ea1573
				}
			case 3:
				clear(b.mask[:255])
			}
			ref = *b
			expected := ref.reclaimConflictsGo(program)
			actual := reclaimConflictsARM(b, &program[0], n)
			if actual != expected || *b != ref || guard.before != 0x01234567 || guard.after != 0x89abcdef {
				return false
			}
		}
	}
	reclaimMasksChecked = true
	return true
}
