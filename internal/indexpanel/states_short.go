//go:build !armprobe

package indexpanel

import "math/bits"

// StateShort keeps the table and the number of arithmetic updates, but
// selects a smaller encoding of parent IDs at every column. Split IDs
// are in increasing physical order. No transient decoder array is needed.
type StateShort struct {
	table StateTables
	plain bool
}

// PlainCommands runs the original ID lists through Go for a matched
// comparison against the compact interpreter. Both share the same scan.
func (p *StateTables) PlainCommands() (*StateShort, error) {
	if p == nil || !p.sparse || p.m == 0 {
		return nil, ErrShape
	}
	return &StateShort{table: *p, plain: true}, nil
}

func selectionSize(n, k int, invert bool) (int, int) {
	size, mode := k, 0
	if invert && n-k < size {
		size, mode = n-k, 1
	}
	if b := (n + 7) / 8; b < size {
		size, mode = b, 2
	}
	return size, mode
}

func encodeSelection(dst, flags []byte, count int, target byte, invert bool) []byte {
	size, mode := selectionSize(len(flags), count, invert)
	at := len(dst)
	if mode == 2 {
		dst = append(dst, make([]byte, size)...)
	}
	for j, v := range flags {
		if mode == 2 {
			if v == target {
				dst[at+j/8] |= 1 << (j % 8)
			}
		} else if (v == target) != (mode == 1) {
			dst = append(dst, byte(j))
		}
	}
	return dst
}

func encodeTrits(dst, flags []byte) []byte {
	for i := 0; i < len(flags); i += 5 {
		val := byte(0)
		for j := min(len(flags), i+5) - 1; j >= i; j-- {
			val = 3*val + flags[j]
		}
		dst = append(dst, val)
	}
	return dst
}

// 0 = unchanged, 1 = split, 2 = corrected singleton.
func shortOpcode(dst, flags []byte, s, c int, flip byte) []byte {
	n := len(flags)
	if n <= 5 {
		var a [5]byte
		for i, v := range flags {
			a[i] = [3]byte{flip, 2, 1 - flip}[v]
		}
		return encodeTrits(dst, a[:n])
	}
	if s == n {
		return append(dst, 129)
	}
	left, _ := selectionSize(n, s, true)
	right, _ := selectionSize(n, c, false)
	r := s + c
	h := 2
	if r <= 9 {
		h = 1
	}
	if 1+(n+4)/5 < left+right+h {
		return encodeTrits(append(dst, 130+flip), flags)
	}
	if r <= 9 {
		dst = append(dst, byte(132+r*(r+1)+2*s)+flip)
	} else {
		ones := c
		if flip != 0 {
			ones = n - s - c
		}
		if s == 0 {
			ones--
		}
		dst = append(dst, byte(s), byte(ones))
	}
	dst = encodeSelection(dst, flags, s, 1, true)
	return encodeSelection(dst, flags, c, 2, false)
}

// Shorten works on parent IDs without inspecting A or B. When a split
// changes the allocation order, translate all later uses and final IDs.
func (p *StateTables) Shorten() (*StateShort, error) {
	if p == nil || !p.sparse || p.m == 0 {
		return nil, ErrShape
	}
	data := []byte{p.data[0]}
	src := p.data[1:]
	var remap [8][256]byte
	var sizes [8]int
	for i := range int(p.data[0]) {
		t := int(src[0])
		sizes[i] = 1 + int(src[1])
		columns := src[3 : 3+t]
		data = append(data, src[:3+t]...)
		src = src[3+t:]
		ids := &remap[i]
		n := 1
		for _, col := range columns {
			s, c := int(src[0]), int(src[1])
			split := src[2 : 2+s]
			changes := src[2+s : 2+s+c]
			src = src[2+s+c:]
			var flags, child [256]byte
			for j, id := range split {
				k := ids[id]
				flags[k] = 1
				child[k] = byte(n + j)
			}
			for _, id := range changes {
				flags[ids[id]] = 2
			}
			data = shortOpcode(data, flags[:n], s, c, col>>7)
			for k, v := range flags[:n] {
				if v == 1 {
					ids[child[k]] = byte(n)
					n++
				}
			}
		}
		if n != sizes[i] {
			panic("short table extent")
		}
	}
	q := *p
	q.data = p.recode(data, src, &sizes, &remap)
	if len(q.data) > len(p.data) {
		panic("short command grew")
	}
	return &StateShort{table: q}, nil
}

func stateUpdate(w []uint32, from, to int, delta uint64) {
	putRoundEntry(w, to, roundAdd(roundEntry(w, from), delta, false))
}

func consumeSelection(w []uint32, src []byte, n, count int, delta uint64, split bool) int {
	if count == 0 {
		return 0
	}
	size, mode := selectionSize(n, count, split)
	next := n
	switch mode {
	case 0:
		for _, id := range src[:size] {
			j := int(id)
			if split {
				stateUpdate(w, j, next, delta)
				next++
			} else {
				stateUpdate(w, j, j, delta)
			}
		}
	case 1:
		pos := 0
		for j := range n {
			if pos < size && int(src[pos]) == j {
				pos++
				continue
			}
			stateUpdate(w, j, next, delta)
			next++
		}
	case 2:
		for i, x := range src[:size] {
			for v := x; v != 0; v &= v - 1 {
				j := 8*i + bits.TrailingZeros8(v)
				if split {
					stateUpdate(w, j, next, delta)
					next++
				} else {
					stateUpdate(w, j, j, delta)
				}
			}
		}
	}
	return size
}

func shortExpand(w []uint32, b []int8, columns, prog []byte) int {
	putRoundEntry(w, 0, stateBias(b, columns))
	n, pos := 1, 0
	for _, col := range columns {
		delta := stateSign(b, col)
		op := int(prog[pos])
		pos++
		if n <= 5 || op == 130 || op == 131 {
			raw := n <= 5
			if raw {
				pos--
			}
			next := n
			for start := 0; start < n; start += 5 {
				value := prog[pos]
				pos++
				for j := start; j < min(start+5, n); j++ {
					cmd := value % 3
					value /= 3
					if raw {
						cmd = [3]byte{(col >> 7) * 2, (1 - (col >> 7)) * 2, 1}[cmd]
					}
					switch cmd {
					case 1:
						stateUpdate(w, j, next, delta)
						next++
					case 2:
						stateUpdate(w, j, j, delta)
					}
				}
			}
			n = next
			continue
		}
		if op == 129 {
			for i := range n {
				stateUpdate(w, i, n+i, delta)
			}
			n *= 2
			continue
		}
		var s, c int
		if op < 129 {
			s = op
			p := int(prog[pos])
			pos++
			if s == 0 {
				p++
			}
			c = p
			if col >= 128 {
				c = n - s - p
			}
		} else {
			u := op - 132
			r := 0
			for (r+1)*(r+2) <= u {
				r++
			}
			s = (u - r*(r+1)) / 2
			c = r - s
		}
		pos += consumeSelection(w, prog[pos:], n, s, delta, true)
		pos += consumeSelection(w, prog[pos:], n, c, delta, false)
		n += s
	}
	return pos
}

func (p *StateShort) Bytes() int    { return p.table.Bytes() }
func (p *StateShort) WorkLen4() int { return p.table.WorkLen4() }
func (p *StateShort) Mul4(dst []int32, b []int8, w []uint32) error {
	if p == nil || p.table.m <= 0 || len(dst) != 4*p.table.m || len(b) != 4*p.table.k || len(w) < p.WorkLen4() {
		return ErrShape
	}
	var d stateLayout
	d.fields = int(p.table.data[0])
	src := p.table.data[1:]
	base := 0
	for i := range d.fields {
		t, n := int(src[0]), int(src[1])+1
		cols := src[3 : 3+t]
		src = src[3+t:]
		var used int
		if p.plain {
			used = stateAppendGo(w[2*base:2*(base+n)], b, cols, src)
		} else {
			used = shortExpand(w[2*base:2*(base+n)], b, cols, src)
		}
		src = src[used:]
		q := bits.Len(uint(n - 1))
		if p.table.byteRows {
			q = 8
		}
		d.base[i], d.mask[i], d.width[i] = base, (uint64(1)<<q)-1, q
		base += n
		d.rowBits += q
	}
	first := stateRowsNative(dst, w, src, &d)
	if first*4 < len(dst) {
		stateRowsGo(dst, w, src, &d, first)
	}
	return nil
}
