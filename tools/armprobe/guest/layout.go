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
const indexedMagic = 0x3254424c

func layoutCases(header []uint32) bool {
	if header[1] < 16 || header[1] > wire.MaxInput || header[3] > 1 {
		return false
	}
	calibrateBranches()
	pos, end := uintptr(inputAddr+16), uintptr(inputAddr+header[1])
	aligned := header[0] == indexedMagic
	verifiedMask := false
	verifiedCSR := false
	verifiedNear := false
	verifiedShared := false
	if aligned {
		pos += 16
		if !signedDomain() {
			return false
		}
	}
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
		if aligned {
			start = (start + 31) &^ 31
		}
		bottom := (start + m*k + k + 3) &^ 3
		length := bottom + 4*m
		if aligned {
			length = (length + 31) &^ 31
		}
		if int(h[0]) != length {
			return false
		}
		ids := region[uint32](pos+16, count)
		if !verifiedShared {
			for _, code := range ids {
				if code >= sharedMode {
					if !aligned || !sharedDomain() {
						return false
					}
					verifiedShared = true
					break
				}
			}
		}
		if !verifiedNear {
			for _, code := range ids {
				if code >= nearMode {
					if !aligned || !nearDomain() {
						return false
					}
					verifiedNear = true
					break
				}
			}
		}
		if !verifiedCSR {
			for _, code := range ids {
				if code == maskMode+4 {
					if !aligned || !csrDomain() {
						return false
					}
					verifiedCSR = true
					break
				}
			}
		}
		if !verifiedMask {
			for _, code := range ids {
				if code >= maskMode {
					if !aligned || !maskDomain() {
						return false
					}
					verifiedMask = true
					break
				}
			}
		}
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
	if code >= sharedMode {
		return sharedProduct(a, b, want, code-sharedMode)
	}
	if code >= nearMode {
		return nearProduct(a, b, want, code-nearMode)
	}
	if code >= bandMode {
		return bandProduct(a, b, want, code-bandMode)
	}
	if code >= maskMode {
		return maskedProduct(a, b, want, code-maskMode)
	}
	mode := blockdot.Layout(code & 7)
	skip := code&8 != 0
	offset := 4 * int((code>>4)&7)
	shift := int(code>>7) * 32
	plain := mode == 4
	if code>>7 > 127 || mode >= 3 && skip || plain && code != 4 || mode == 7 && offset != 0 {
		return false
	}
	reset()
	m, k := len(want), len(b)
	var left *blockdot.Matrix
	var indexed *blockdot.Indexed
	var uniform *blockdot.Uniform
	var err error
	size, work, live, addr, meta := len(a), 0, 0, 0, -1
	if plain {
		start()
		end()
	} else if mode == 5 {
		start()
		indexed, err = blockdot.PackIndex(a, m, k, offset)
		end()
		if err != nil {
			return false
		}
		size, work, live = indexed.Bytes(), indexed.WorkLen(), indexed.Nonflat()
		addr, meta = indexed.Offset(), indexed.Flat()
	} else if mode >= 6 {
		if mode == 6 {
			start()
			uniform, err = blockdot.PackSigned(a, m, k, offset)
			end()
		} else {
			start()
			uniform, err = blockdot.BindBytes(a, m, k)
			end()
		}
		if err != nil {
			return false
		}
		size, work, addr = uniform.Bytes(), uniform.WorkLen(), uniform.Offset()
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
	} else if indexed != nil {
		start()
		err = indexed.Right(b, buf[:work:work])
		end()
		if err != nil {
			return false
		}
		start()
		err = indexed.Mul(dst[:m:m], buf[:work:work])
		end()
	} else if uniform != nil {
		start()
		err = uniform.Right(b, buf[:work:work])
		end()
		if err != nil {
			return false
		}
		start()
		err = uniform.Mul(dst[:m:m], buf[:work:work])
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

// Every offset and signed input byte goes through the actual ARM packer.
// Reset the arena on each check. The input vector resides outside it.
func signedDomain() bool {
	values := region[int8](workAddr, 128)
	clear(values)
	for i := range values {
		for v := -128; v < 128; v++ {
			values[i] = int8(v)
			reset()
			_, err := blockdot.PackSigned(values, 1, len(values), 0)
			if (err == nil) != (v >= -8 && v < 8) {
				return false
			}
		}
		values[i] = 0
	}
	return true
}
