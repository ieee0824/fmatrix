//go:build !armprobe || (bookprobe && tritprobe && code16probe && statesprobe)

package indexpanel

// tritBookBasis packs the body only. The caller has checked that a is
// ternary and that each logical command reads two distinct initialized
// slots, has no reserved bits and accesses only slots in [0,slots).
// No slot holds more than one signed occurrence in a plain row.
func tritBookBasis(dst []byte, a []int8, m, slots int, dual bool, commands []uint32) bool {
	if m < 1 || m > 4096 || len(a) != 128*m || slots < 128 || slots > 512 || dual && slots > 256 {
		return false
	}
	headers := m
	if !dual {
		headers += m
	}
	end := len(dst) - headers
	if end < 0 || end > 256*m || end&1 != 0 {
		return false
	}
	var row [512]int8
	var negative [128]uint16
	lo, hi := 0, len(dst)
	for i := range m {
		copy(row[:128], a[i*128:i*128+128])
		clear(row[128:slots])
		for _, op := range commands {
			x, y, z := op&511, op>>9&511, op>>23
			v, w := row[x], row[y]
			if op&(1<<19) != 0 {
				w = -w
			}
			if v != 0 && v == w {
				row[x], row[y] = 0, 0
			} else {
				v = 0
			}
			// Read both operands before testing the destination. A miss
			// still writes the right table, so no old use may remain.
			if row[z] != 0 {
				return false
			}
			row[z] = v
		}
		start := lo
		if dual {
			for j, v := range row[:slots] {
				if v == 0 {
					continue
				}
				if lo == end {
					return false
				}
				// Offset 16*j, plus 8 only when v is -1 (byte 0xff).
				dst[lo], dst[lo+1] = byte(j<<4)|(byte(v)&8), byte(j>>4)
				lo += 2
			}
			hi--
			dst[hi] = byte(128 - (lo-start)/2)
			continue
		}
		n := 0
		for j, v := range row[:slots] {
			if v < 0 {
				negative[n] = uint16(j) << 3
				n++
			} else if v > 0 {
				if lo == end {
					return false
				}
				dst[lo], dst[lo+1] = byte(j<<3), byte(j>>5)
				lo += 2
			}
		}
		if end-lo < 2*n {
			return false
		}
		hi -= 2
		dst[hi+1], dst[hi] = byte(128-(lo-start)/2), byte(128-n)
		for _, off := range negative[:n] {
			dst[lo], dst[lo+1] = byte(off), byte(off>>8)
			lo += 2
		}
	}
	return lo == hi
}
