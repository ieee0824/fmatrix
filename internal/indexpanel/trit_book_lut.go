//go:build !armprobe || (bookprobe && tritprobe && code16probe && statesprobe)

package indexpanel

import "encoding/binary"

// A symbol has the canonical balanced-ternary key in bits 0..11, its block
// in 12..18 and the support within this block in 20..27. The high flags
// are used only after the command replay. No entry contains a row number.
const (
	tritLUTKey      = uint32(4095)
	tritLUTTag      = uint32(0x7ffff)
	tritLUTSupport  = uint32(0xff00000)
	tritLUTLive     = uint32(1 << 29)
	tritLUTRequired = uint32(1 << 30)
	tritLUTHash     = uint32(0x9e3779b1)
)

var tritLUTDomain = [...]int{0, 1, 4, 13, 40, 121, 364, 1093, 3280}

// Simulate the distinct-support additions. The only overlapping operands
// allowed in a LUT are the certified three steps of the last in-place pair.
// Commands are logical and have the same meaning for both reader types.
func tritLUTProgram(symbol *[512]uint32, widths, order []byte, commands []uint32, slots int) (int, bool) {
	at, domain := 0, 0
	for block, width := range widths {
		w := int(width)
		if w < 1 || w > 8 || at+w > 128 {
			return 0, false
		}
		domain += tritLUTDomain[w]
		key := uint32(1)
		for j := w - 1; j >= 0; j-- {
			col := order[at+j]
			if col >= 128 || symbol[col] != 0 {
				return 0, false
			}
			symbol[col] = uint32(block)<<12 | (1 << (20 + j)) | key
			key *= 3
		}
		at += w
	}
	if at != 128 {
		return 0, false
	}
	peak := 128
	for i := 0; i < len(commands); i++ {
		word := commands[i]
		x, y, z := word&511, (word>>9)&511, word>>23
		if word&0x740000 != 0 || int(z) >= slots {
			return 0, false
		}
		a, b := symbol[x], symbol[y]
		if a == 0 || b == 0 || (a^b)&(tritLUTTag&^tritLUTKey) != 0 || a&b&tritLUTSupport != 0 {
			return 0, false
		}
		u, v := a&tritLUTKey, b&tritLUTKey
		if u <= v {
			return 0, false
		}
		tag := (a | b) &^ tritLUTKey
		if word&(1<<19) != 0 {
			symbol[z] = tag | (u - v)
		} else {
			symbol[z] = tag | (u + v)
			// Y = X+Y, X = 2X, X = X-Y. The final slots are
			// the ordinary sum and difference of the original inputs.
			if z == y && i+2 < len(commands) &&
				commands[i+1] == x|x<<9|x<<23 &&
				commands[i+2] == x|y<<9|1<<19|x<<23 {
				symbol[x] = tag | (u - v)
				i += 2
			}
		}
		peak = max(peak, int(z)+1)
	}
	return domain, peak == slots
}

// Require one live listing per root. A backward pass checks that every
// update contributes to a listed root before its slot is overwritten.
func tritLUTRoots(symbol *[512]uint32, entries []byte, commands []uint32, slots int) (int, bool) {
	n := 0
	for i := 0; i < len(entries); i += 2 {
		id := int(binary.LittleEndian.Uint16(entries[i:])) - 1
		if id < 0 {
			continue
		}
		if id >= slots || symbol[id] == 0 || symbol[id]&tritLUTRequired != 0 {
			return 0, false
		}
		symbol[id] |= tritLUTRequired | tritLUTLive
		n++
	}
	for i := len(commands) - 1; i >= 0; i-- {
		word := commands[i]
		z := word >> 23
		if symbol[z]&tritLUTLive == 0 {
			return 0, false
		}
		symbol[z] &^= tritLUTLive
		symbol[word&511] |= tritLUTLive
		symbol[(word>>9)&511] |= tritLUTLive
	}
	return n, true
}

// tritBookLUT emits just the row body. The caller has checked the ternary
// input and logical command field bounds. Hints are a column permutation,
// block widths and one compact directory for the whole left matrix.
func tritBookLUT(dst []byte, a []int8, m, slots int, dual bool, commands []uint32, hints []byte) bool {
	if m < 1 || m > 4096 || len(a) != 128*m || slots < 128 || slots > 512 ||
		dual && slots > 256 || len(hints) < 132 {
		return false
	}
	blocks, shift := int(hints[0]), uint(hints[1])
	size := int(binary.LittleEndian.Uint16(hints[2:]))
	start := (132 + blocks + 1) &^ 1
	if blocks < 1 || blocks > 128 || size < 1 || size > 1024 || len(hints) != start+2*size ||
		blocks&1 != 0 && hints[start-1] != 0 ||
		shift != 0 && (shift < 22 || shift > 31 || size != 1<<(32-shift)) {
		return false
	}
	order, widths, entries := hints[4:132], hints[132:132+blocks], hints[start:]
	var symbol [512]uint32
	domain, ok := tritLUTProgram(&symbol, widths, order, commands, slots)
	if !ok || shift == 0 && size != domain {
		return false
	}
	unused, ok := tritLUTRoots(&symbol, entries, commands, slots)
	if !ok || shift != 0 && unused*2 > size {
		return false
	}

	var neg [128]uint16
	lo, hi := 0, len(dst)
	for i := range m {
		row := a[128*i : 128*i+128]
		hi--
		if !dual {
			hi--
		}
		if hi < lo {
			return false
		}
		base, next, written, n := 0, 0, lo, 0
		for block, width := range widths {
			w := int(width)
			stop := next + w
			q := 0
			for next < stop {
				q = 3*q + int(row[order[next]])
				next++
			}
			first := base
			base += tritLUTDomain[w]
			if q == 0 {
				continue
			}
			minus := q < 0
			if minus {
				q = -q
			}
			key := uint32(block)<<12 | uint32(q)
			index := first + q - 1
			if shift != 0 {
				index = int((key * tritLUTHash) >> shift)
			}
			var id int
			for {
				id = int(binary.LittleEndian.Uint16(entries[2*index:])) - 1
				if id < 0 {
					return false
				}
				if symbol[id]&tritLUTTag == key {
					break
				}
				if shift == 0 {
					return false
				}
				index = (index + 1) & (size - 1)
			}
			if symbol[id]&tritLUTRequired != 0 {
				symbol[id] &^= tritLUTRequired
				unused--
			}
			if minus && !dual {
				neg[n] = uint16(8 * id)
				n++
				continue
			}
			if written+2 > hi {
				return false
			}
			if dual {
				id *= 2
				if minus {
					id++
				}
			}
			binary.LittleEndian.PutUint16(dst[written:], uint16(8*id))
			written += 2
		}
		pos := (written - lo) / 2
		if dual {
			dst[hi] = byte(128 - pos)
		} else {
			if written+2*n > hi {
				return false
			}
			for _, offset := range neg[:n] {
				binary.LittleEndian.PutUint16(dst[written:], offset)
				written += 2
			}
			dst[hi+1], dst[hi] = byte(128-pos), byte(128-n)
		}
		lo = written
	}
	return lo == hi && unused == 0
}
