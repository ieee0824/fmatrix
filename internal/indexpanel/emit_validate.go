//go:build !armprobe || (emitprobe && reclaimprobe && pairs512probe && threadprobe && reedprobe && ribbonprobe && sproutprobe && quadsprobe && tilesprobe && biasprobe && arborprobe && turnsprobe && alternatingprobe && octetprobe && rotorprobe && twinsprobe)

package indexpanel

import (
	"encoding/binary"
	"unsafe"

	"fmatrix/internal/arbor"
)

// A nonempty support denotes a sum of distinct original columns.
// Zero is reserved for slots that are undefined or double-count a
// column. Even a structurally valid recipe may contain unused sums
// with overlapping children. Such a slot poisons its descendants.
type emitSupport [2]uint64

func (s *emitSupport) add(v *emitSupport) bool {
	if v[0]|v[1] == 0 || (s[0]&v[0])|(s[1]&v[1]) != 0 {
		return false
	}
	s[0] |= v[0]
	s[1] |= v[1]
	return true
}

type emitValidation struct {
	table   [256]emitSupport
	flip    emitSupport
	changed [256]bool
	seen    [16384 / 32]uint32
}

// Copy both sources before overwriting z. The two input slots may
// include the output slot itself, even on the very first instruction.
func (v *emitValidation) merge(x, y, z byte) {
	s := v.table[x]
	if s == (emitSupport{}) || !s.add(&v.table[y]) {
		s = emitSupport{}
	}
	v.table[z] = s
}

// Transpose the bits inside each group of 32 columns. A little-endian
// word loads four lane bits, one in the low bit of each byte. Eight
// consecutive words pack into one uint32 by shifts and ORs.
func emitBit(j int) uint64 {
	return 1 << uint((j&32)+8*(j&3)+((j>>2)&7))
}

func (v *emitValidation) init(r *arbor.Recipe) {
	for j := range 128 {
		bit := emitBit(j)
		v.table[1+j][j/64] = bit
		if r.Flipped(j) {
			v.flip[j/64] |= bit
		}
	}
	for j := range r.Count() {
		x, y := r.Pair(j)
		v.merge(byte(1+x), byte(1+y), byte(129+j))
	}
}

func (v *emitValidation) matches(row *[128]int8, ids []byte) bool {
	var sum emitSupport
	var last byte
	for _, id := range ids {
		if id <= last || !sum.add(&v.table[id]) {
			return false
		}
		last = id
	}
	sum[0] ^= v.flip[0]
	sum[1] ^= v.flip[1]
	if uintptr(unsafe.Pointer(row))&3 != 0 || binary.NativeEndian.Uint16([]byte{1, 0}) != 1 {
		for j, x := range row {
			if uint8(x) > 1 || (x == 1) != (sum[j/64]&emitBit(j) != 0) {
				return false
			}
		}
		return true
	}
	// A full, four-byte aligned row, read-only and exactly 128 bytes.
	// Check the original words too. Shifting first could discard a bad
	// high bit or let it alias a different, legitimately set bit.
	words := (*[32]uint32)(unsafe.Pointer(row))
	want := [4]uint32{uint32(sum[0]), uint32(sum[0] >> 32), uint32(sum[1]), uint32(sum[1] >> 32)}
	var check uint32
	for j := range 4 {
		k := j * 8
		a, b := words[k], words[k+1]
		check |= a | b
		got := a | b<<1
		a, b = words[k+2], words[k+3]
		check |= a | b
		got |= a<<2 | b<<3
		a, b = words[k+4], words[k+5]
		check |= a | b
		got |= a<<4 | b<<5
		a, b = words[k+6], words[k+7]
		check |= a | b
		got |= a<<6 | b<<7
		if got != want[j] {
			return false
		}
	}
	return check&0xfefefefe == 0
}

// validateEmit verifies the complete, unpadded host schedule against
// the original binary matrix, independently of the right operand.
// Neither packet nor recipe may change between validation and packing.
func validateEmit(a []int8, m int, r *arbor.Recipe, packet []byte) bool {
	if m < 1 || m > 16384 || len(a) != 128*m || len(packet) < 2 || !r.Valid(128, arbor.Center) {
		return false
	}
	stages := int(binary.LittleEndian.Uint16(packet))
	if stages < 1 || stages > 257 || stages > m {
		return false
	}
	packet = packet[2:]
	var v emitValidation
	v.init(r)
	remaining, total := m, 0
	for stage := range stages {
		if len(packet) < 2 {
			return false
		}
		delta, groups := int(packet[0]), int(packet[1])
		packet = packet[2:]
		total += delta
		if delta > 254 || total > 256 || (stage > 0 && delta == 0) ||
			(delta != 0 && r.Count() != 127) || groups < 1 || groups > remaining || len(packet) < 3*delta {
			return false
		}
		for range delta {
			x, y, z := packet[0], packet[1], packet[2]
			if x == 0 || x >= y || z == 0 || v.changed[x] || v.changed[y] {
				return false
			}
			v.merge(x, y, z)
			v.changed[z] = true
			packet = packet[3:]
		}
		prevWidth, prevCount, prevPos := -1, 0, -1
		for range groups {
			if len(packet) < 2 {
				return false
			}
			width, count := int(packet[0]), 1+int(packet[1])
			packet = packet[2:]
			if width > 128 || width < prevWidth || (width == prevWidth && prevCount != 256) || count > remaining || len(packet) < count*(2+width) {
				return false
			}
			if width != prevWidth {
				prevPos = -1
			}
			prevWidth, prevCount = width, count
			remaining -= count
			for range count {
				pos := int(binary.LittleEndian.Uint16(packet))
				if pos <= prevPos || pos >= m {
					return false
				}
				prevPos = pos
				bit := uint32(1) << uint(pos&31)
				if v.seen[pos/32]&bit != 0 {
					return false
				}
				v.seen[pos/32] |= bit
				if !v.matches((*[128]int8)(a[128*pos:]), packet[2:2+width]) {
					return false
				}
				packet = packet[2+width:]
			}
		}
	}
	return remaining == 0 && len(packet) == 0
}
