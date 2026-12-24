//go:build arm && armprobe && !columns

package main

import (
	"fmatrix/internal/blockdot"
	"fmatrix/internal/worddot"
	"fmatrix/tools/armprobe/wire"
)

// LBT1 carries m*k left bytes, k right bytes and m expected int32s.
// Each method word selects a layout, skip bit, payload displacement
// and a right-word buffer displaced by a multiple of a cache line.
const layoutMagic = 0x3154424c

func layoutCases(header []uint32) bool {
	if header[1] < 16 || header[1] > wire.MaxInput || header[3] > 1 {
		return false
	}
	calibrateBranches()
	pos, end := uintptr(inputAddr+16), uintptr(inputAddr+header[1])
	for t := uint32(0); t < header[2]; t++ {
		if pos+16 > end {
			return false
		}
		h := region[uint32](pos, 4)
		m, k, count := int(h[1]), int(h[2]), int(h[3])
		if k <= 0 || k > 131071 || m <= 0 || m > wire.MaxInput/k || m >= wire.MaxOutput/4 ||
			count <= 0 || count > 1024 || h[0] > wire.MaxInput || pos+uintptr(h[0]) > end {
			return false
		}
		start := 16 + 4*count
		bottom := (start + m*k + k + 3) &^ 3
		if int(h[0]) != bottom+4*m {
			return false
		}
		ids := region[uint32](pos+16, count)
		a := region[int8](pos+uintptr(start), m*k)
		b := region[int8](pos+uintptr(start+m*k), k)
		want := region[int32](pos+uintptr(bottom), m)
		put(t + 1)
		for i := range count {
			index := i
			if header[3] != 0 {
				index = count - 1 - i
			}
			put(ids[index])
			if !layoutProduct(a, b, want, ids[index]) {
				return false
			}
		}
		pos += uintptr(h[0])
	}
	return pos == end
}

func layoutProduct(a, b []int8, want []int32, code uint32) bool {
	mode := blockdot.Layout(code & 7)
	skip := code&8 != 0
	offset := 4 * int((code>>4)&7)
	shift := int(code>>7) * 32
	plain := mode == 4
	if code>>7 > 127 || mode > 4 || plain && code != 4 {
		return false
	}
	reset()
	m, k := len(want), len(b)
	var left *blockdot.Matrix
	var err error
	size, work, live, addr, meta := len(a), 0, 0, 0, -1
	if plain {
		start()
		end()
	} else {
		start()
		left, err = blockdot.Pack(a, m, k, mode, offset)
		end()
		if err != nil || left.Offset() != offset {
			return false
		}
		size, work, live = left.Bytes(), left.WorkLen(), left.Nonflat()
		addr, meta = left.Offset(), left.MetaOffset()
	}
	if 4*(work+1)+shift > wire.MaxWork {
		return false
	}
	put(uint32(size))
	put(uint32(work * 4))
	put(uint32(live))
	put(uint32(addr))
	put(uint32(meta))
	put(allocated())
	dst := region[int32](outputAddr, m+1)
	for i := range dst {
		dst[i] = 0x5aa55aa5
	}
	buf := region[uint32](workAddr+uintptr(shift), work+1)
	for i := range buf {
		buf[i] = 0xa5a5a5a5
	}
	before := allocated()
	if plain {
		start()
		end()
		start()
		worddot.Unrolled(dst[:m:m], a, b, m, k, 1, nil)
		end()
	} else {
		start()
		err = left.Right(b, buf[:work:work])
		end()
		if err != nil {
			return false
		}
		start()
		err = left.Mul(dst[:m:m], buf[:work:work], skip)
		end()
	}
	if err != nil || before != allocated() || dst[m] != 0x5aa55aa5 || buf[work] != 0xa5a5a5a5 {
		return false
	}
	for i, v := range want {
		if dst[i] != v {
			put(uint32(i + 1))
			put(uint32(dst[i]))
			return false
		}
	}
	put(0)
	return true
}
