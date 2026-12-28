//go:build arm.6 && armprobe && openingprobe && !zeroprobe && !purego

package indexpanel

import "unsafe"

// CheckOpeningARM exercises the assembly before the guest brackets setup.
// Build the lookup tables once for the rejection tests so the validation
// loop remains cheap enough to repeat in either measurement order.
func CheckOpeningARM() bool {
	var in [32]uint32
	var right [128]uint32
	var out [6]int32
	var enc [6]uint32
	var space [8194]uint32
	start := int(uintptr(unsafe.Pointer(&space[0]))&4) >> 2
	w := space[start : start+8192]
	row := unsafe.Slice((*int8)(unsafe.Pointer(&in[0])), 128)
	b := unsafe.Slice((*int8)(unsafe.Pointer(&right[0])), 512)
	buf := unsafe.Slice((*byte)(unsafe.Pointer(&enc[1])), 16)
	out[0], out[5] = 100007, 300101
	enc[0], enc[5] = 77, 88
	for j := range right {
		right[j] = 0x01ff7f80
	}
	for mode := Stream4; mode <= StreamSparse; mode++ {
		p := Opening{src: row, m: 1, mode: mode}
		if mode == Keep4 {
			p.rows = buf
		}
		width := 4
		if mode == Stream8 {
			width = 8
		}
		for j := range row {
			row[j] = 1
		}
		if v, ok := p.nativeOpening(out[1:5], b, w, width); !ok || v != 0x01010101 ||
			out[1] != -16384 || out[2] != 16256 || out[3] != -128 || out[4] != 128 {
			return false
		}
		if mode == Keep4 {
			for i := range row {
				row[i] = int8((i/8+7)>>(i&7)) & 1
			}
			if p.Mul4(out[1:5], b, w) != nil {
				return false
			}
			n := int32(0)
			for _, v := range row {
				n += int32(v)
			}
			for i, x := range buf {
				if x != byte(i+7) {
					return false
				}
			}
			q, e := p.Retained()
			if e != nil {
				return false
			}
			clear(row)
			for j := range right {
				right[j] = 0xff017f80
			}
			if q.Mul4(out[1:5], b, w) != nil || out[1] != -128*n || out[2] != 127*n || out[3] != n || out[4] != -n {
				return false
			}
			for j := range right {
				right[j] = 0x01ff7f80
			}
		}
		clear(row)
		var keep *byte
		if mode == Keep4 {
			keep = &buf[0]
		}
		for i := range row {
			for bit := 1; bit <= 7; bit++ {
				row[i] = int8(1<<bit) | 1
				var check uint32
				if mode == StreamSparse {
					check = openSparseARM(&out[1], &row[0], &b[0], 1)
				} else {
					check = openARM(&out[1], &row[0], &w[0], keep, 1, width)
				}
				if check&0xfefefefe == 0 {
					return false
				}
			}
			row[i] = 0
		}
	}
	return out[0] == 100007 && out[5] == 300101 && enc[0] == 77 && enc[5] == 88
}
