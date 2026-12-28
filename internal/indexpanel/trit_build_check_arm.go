//go:build arm.6 && armprobe && tritprobe && !purego && !zeroprobe

package indexpanel

import "unsafe"

var tritBuildChecked bool

// Operands here are logical. The first eight instructions cover both
// endpoints and every source/destination alias. Next double a signed
// input up to a magnitude of 16384, then roll through all writable slots.
func tritBuildTestOp(i, last int) (x, y, z int, sub bool) {
	switch i {
	case 0:
		return 0, 0, last, false
	case 1:
		return last, 0, last, true
	case 2:
		return 1, last, last, true
	case 3:
		return last, last, 0, true
	case 4:
		return 0, 1, 0, true
	case 5:
		return 0, 0, 0, false
	case 6:
		return last, last, last, false
	case 7:
		return last, last, last, true
	case 8:
		return 1, 1, last, false
	case 9, 10, 11, 12, 13, 14:
		return last, last, last, false
	case 15:
		return last, 1, 0, true
	}
	q := (i - 16) / 3
	k := 124 + q%(last-123)
	a, b := 1+q%123, 1+(7*q+1)%123
	switch (i - 16) % 3 {
	case 0:
		return a, b, k, q&1 != 0
	case 1:
		return k, a, k, q&2 != 0
	default:
		return b, k, k, q&4 != 0
	}
}

func checkTritBuildRun(dual bool, slots, count int) bool {
	var words [1028]uint32
	at := 1
	if uintptr(unsafe.Pointer(&words[at]))&7 != 0 {
		at++
	}
	for i := range words {
		words[i] = 0x3ea5f087 ^ uint32(i)*0x8a91b423
	}
	want := words
	var values [512][4]int32
	stride := 1
	if dual {
		stride = 2
	}
	// The reference keeps four independent int32 values. Only the input
	// and final comparison use the physical (0,2),(1,3) packing.
	write := func(target *[1028]uint32, j int) {
		for sign := range stride {
			off := at + 2*(stride*j+sign)
			for lane := range 2 {
				lo := values[j][lane] * int32(1-2*sign)
				hi := values[j][lane+2] * int32(1-2*sign)
				target[off+lane] = uint32(uint16(lo)) | uint32(uint16(hi))<<16
			}
		}
	}
	for i := range 128 {
		values[i] = [4]int32{int32(int8(77*i - 128)), int32(int8(127 - 19*i)), int32(int8(3*i + 1)), int32(int8(-13*i - 1))}
		if i == 1 {
			values[i] = [4]int32{127, -128, -1, 1}
		}
		write(&words, i)
		write(&want, i)
	}
	code := make([]uint32, count+4)
	off := 1 + count%2
	for i := range code {
		code[i] = uint32(stride) | uint32(stride)<<9
	}
	for i := range count {
		x, y, z, sub := tritBuildTestOp(i, slots-1)
		var sign uint32
		if sub {
			sign = 1
		}
		v := values[x]
		for lane := range v {
			v[lane] += (1 - 2*int32(sign)) * values[y][lane]
			if v[lane] < -32767 || v[lane] > 32767 {
				return false
			}
		}
		values[z] = v
		write(&want, z)
		if dual {
			x, y, z, sign = 2*x, 2*y+int(sign), 2*z, 0
		}
		code[off+i] = uint32(x) | uint32(y)<<9 | sign<<19 | uint32(z)<<23
	}
	saved := append([]uint32(nil), code...)
	p := (*byte)(unsafe.Pointer(&code[off]))
	if dual {
		tritBuildDualARM(&words[at], p, count)
	} else {
		tritBuildARM(&words[at], p, count)
	}
	for i, v := range saved {
		if code[i] != v {
			return false
		}
	}
	return words == want
}

// CheckTritBuildARM exercises short prefixes, every initial remainder, the
// largest supported programs, and full-prefix overwrite with no free slots.
func CheckTritBuildARM() bool {
	if tritBuildChecked {
		return true
	}
	for _, dual := range []bool{false, true} {
		maxSlots := 512
		if dual {
			maxSlots = 256
		}
		for count := 1; count <= 17; count++ {
			if !checkTritBuildRun(dual, maxSlots, count) {
				return false
			}
		}
		if !checkTritBuildRun(dual, 128, 257) ||
			!checkTritBuildRun(dual, maxSlots, 4095) ||
			!checkTritBuildRun(dual, maxSlots, 4096) {
			return false
		}
	}
	tritBuildChecked = true
	return true
}
