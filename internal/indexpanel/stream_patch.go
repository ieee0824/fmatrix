//go:build !armprobe || streamprobe

package indexpanel

import "encoding/binary"

// The input is the trusted, row/column-ordered tail of a dual plan.
// A second identical triple denotes magnitude two. Its high column bit
// is the sign, not part of the column index. See codec/STREAM.md, §5.
func streamPatchStep(d []byte) int {
	if len(d) >= 6 && d[2] == d[5] && d[0] == d[3] && d[1] == d[4] {
		return 6
	}
	return 3
}

func patchWordsBytes(d []byte) int {
	size, prev := 0, 0
	for len(d) != 0 {
		row := int(binary.LittleEndian.Uint16(d))
		size += 2 * (1 + ((row-prev)/127+511)/512)
		prev = row
		d = d[streamPatchStep(d):]
	}
	return size
}

// A. Seven bits of row delta, two bits for +1,-1,+2,-2, seven for
// the column. Delta 127 consumes only a skip, never an output access.
func packPatchWords(d []byte) []byte {
	if len(d) == 0 {
		return nil
	}
	out := make([]byte, 0, patchWordsBytes(d))
	prev := 0
	for len(d) != 0 {
		row := int(binary.LittleEndian.Uint16(d))
		gap := row - prev
		prev = row
		for gap >= 127 {
			v := min(gap/127, 512)
			out = binary.LittleEndian.AppendUint16(out, uint16(0xfe00+v-1))
			gap -= 127 * v
		}
		step := streamPatchStep(d)
		word := gap<<9 | int(d[2])
		if step == 6 {
			word |= 1 << 8
		}
		out = binary.LittleEndian.AppendUint16(out, uint16(word))
		d = d[step:]
	}
	return out
}

// The local accumulator is a copy of one predicted row. Widen the
// signed input before multiplying, including when B contains -128.
var streamPatchFactor = [4]int32{1, -1, 2, -2}

func streamPatchAdd(acc *[4]int32, b []int8, col, code int) {
	rhs := (*[4]int8)(b[col*4:])
	s := streamPatchFactor[code]
	acc[0] += int32(rhs[0]) * s
	acc[1] += int32(rhs[1]) * s
	acc[2] += int32(rhs[2]) * s
	acc[3] += int32(rhs[3]) * s
}

func patchWordsGo(dst []int32, b []int8, d []byte) {
	row := 0
	for len(d) != 0 {
		word := int(binary.LittleEndian.Uint16(d))
		d = d[2:]
		for word>>9 == 127 {
			row += 127 * (1 + (word & 511))
			word = int(binary.LittleEndian.Uint16(d))
			d = d[2:]
		}
		row += word >> 9
		p := (*[4]int32)(dst[4*row:])
		acc := *p
		for {
			streamPatchAdd(&acc, b, word&127, (word>>7)&3)
			// Only an ordinary zero-delta word can extend this row.
			if len(d) == 0 || d[1] >= 2 {
				break
			}
			word = int(binary.LittleEndian.Uint16(d))
			d = d[2:]
		}
		*p = acc
	}
}

// B. For k <= 64 a byte names a column and its coefficient. Otherwise
// the order of a same-magnitude pair encodes its scale. One row flag
// describes the unmatched item, or the final mixed pair.
func streamPatchShape(d []byte) (used, n, doubles int) {
	for used < len(d) && d[used] == d[0] && d[used+1] == d[1] {
		step := streamPatchStep(d[used:])
		if step == 6 {
			doubles++
		}
		used += step
		n++
	}
	return
}

func patchRowsBytes(d []byte, k int) int {
	g := 32
	if k > 64 {
		g = 16
	}
	size, next := 0, 0
	for len(d) != 0 {
		row := int(binary.LittleEndian.Uint16(d))
		gap := row - next
		used, n, _ := streamPatchShape(d)
		switch {
		case n <= 6 && gap < g:
			size += 1 + n
		case n <= 8 && gap < 63*g:
			size += 2 + n
		default:
			size += 4 + n
		}
		next = row + 1
		d = d[used:]
	}
	return size
}

func packPatchRows(d []byte, k int) []byte {
	if len(d) == 0 {
		return nil
	}
	r := 0
	if k > 64 {
		r = 1
	}
	g := 32 >> r
	out := make([]byte, 0, patchRowsBytes(d, k))
	next := 0
	for len(d) != 0 {
		row := int(binary.LittleEndian.Uint16(d))
		gap := row - next
		next = row + 1
		used, n, doubles := streamPatchShape(d)
		z := doubles & r
		ctrl := (n-1)<<r | z
		switch {
		case n <= 6 && gap < g:
			out = append(out, byte((n-1)<<5|gap<<r|z))
		case n <= 8 && gap < 63*g:
			out = append(out, byte(192+gap/g), byte((gap%g)<<(3+r)|ctrl))
		default:
			out = append(out, 255, d[0], d[1], byte(ctrl))
		}
		body := d[:used]
		d = d[used:]
		if r == 0 {
			for len(body) != 0 {
				step := streamPatchStep(body)
				id := body[2]
				item := id&63 | (id&128)>>1
				if step == 6 {
					item |= 128
				}
				out = append(out, item)
				body = body[step:]
			}
			continue
		}
		// Columns arrive in increasing order, independently of sign.
		// Emit each pair as soon as its second member arrives.
		pending := [2]int{-1, -1}
		for len(body) != 0 {
			step := streamPatchStep(body)
			id := body[2]
			body = body[step:]
			mag := step/3 - 1
			prev := pending[mag]
			if prev < 0 {
				pending[mag] = int(id)
				continue
			}
			if mag == 0 {
				out = append(out, byte(prev), id)
			} else {
				out = append(out, id, byte(prev))
			}
			pending[mag] = -1
		}
		// An unmatched pair is always in the order magnitude 1, then 2.
		for _, id := range pending {
			if id >= 0 {
				out = append(out, byte(id))
			}
		}
	}
	return out
}

func patchRowsGo(dst []int32, b []int8, d []byte) {
	r := 0
	if len(b) > 4*64 {
		r = 1
	}
	next := 0
	for len(d) != 0 {
		h := int(d[0])
		if h < 32 {
			// A short singleton fits in two bytes, including its header.
			row := next + (h >> r)
			p := (*[4]int32)(dst[4*row:])
			id := int(d[1])
			if r == 0 {
				streamPatchAdd(p, b, id&63, id>>6)
			} else {
				streamPatchAdd(p, b, id&127, (h&1)<<1|id>>7)
			}
			next = row + 1
			d = d[2:]
			continue
		}
		var row, n, z int
		switch {
		case h < 192:
			row = next + ((h & 31) >> r)
			n, z = 1+(h>>5), h&r
			d = d[1:]
		case h < 255:
			arg := (h-192)<<8 | int(d[1])
			row = next + (arg >> (3 + r))
			n, z = 1+((arg>>r)&7), arg&r
			d = d[2:]
		default:
			row = int(binary.LittleEndian.Uint16(d[1:]))
			n, z = 1+(int(d[3])>>r), int(d[3])&r
			d = d[4:]
		}
		next = row + 1
		p := (*[4]int32)(dst[4*row:])
		acc := *p
		body := d[:n]
		d = d[n:]
		if r == 0 {
			for _, id := range body {
				streamPatchAdd(&acc, b, int(id&63), int(id>>6))
			}
		} else {
			tail := n & 1
			if tail == 0 {
				tail = 2 * z
			}
			for len(body) > tail {
				i, j := int(body[0]), int(body[1])
				body = body[2:]
				scale := 0
				if i&127 > j&127 {
					scale = 2
				}
				streamPatchAdd(&acc, b, i&127, scale|i>>7)
				streamPatchAdd(&acc, b, j&127, scale|j>>7)
			}
			switch tail {
			case 1:
				id := int(body[0])
				streamPatchAdd(&acc, b, id&127, z<<1|id>>7)
			case 2:
				i, j := int(body[0]), int(body[1])
				streamPatchAdd(&acc, b, i&127, i>>7)
				streamPatchAdd(&acc, b, j&127, 2|j>>7)
			}
		}
		*p = acc
	}
}
