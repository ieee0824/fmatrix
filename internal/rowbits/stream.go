package rowbits

import "math/bits"

// Fields are at most 19 bits, with at most seven bits carried across fields.
type writer struct {
	dst  []byte
	next int
	buf  uint32
	used uint
}

func (w *writer) put(v int, width uint) {
	w.buf = w.buf<<width | uint32(v)
	w.used += width
	for w.used >= 8 {
		w.used -= 8
		w.dst[w.next] = byte(w.buf >> w.used)
		w.next++
	}
}

func (w *writer) finish() int {
	if w.used != 0 {
		w.dst[w.next] = byte(w.buf << (8 - w.used))
		w.next++
	}
	return w.next
}

type reader struct {
	src   []byte
	next  int
	buf   uint32
	left  uint
	short bool
}

func (r *reader) get(width uint) int {
	for r.left < width {
		if r.next == len(r.src) {
			r.short = true
			return 0
		}
		r.buf = r.buf<<8 | uint32(r.src[r.next])
		r.next++
		r.left += 8
	}
	r.left -= width
	return int(r.buf>>r.left) & (1<<width - 1)
}

func (r *reader) finish() int {
	if r.short || r.buf&(1<<r.left-1) != 0 {
		return 0
	}
	return r.next
}

// Position masks have bit zero for the first row. Within a fixed weight
// their numerical order is colex order. Only weights 2 and 3 need ranking.
func choose(n, k int) int {
	switch k {
	case 1:
		return n
	case 2:
		return n * (n - 1) / 2
	default: // k == 3
		return n * (n - 1) * (n - 2) / 6
	}
}

func rank(mask byte) int {
	v := 0
	for k := 1; mask != 0; k++ {
		v += choose(bits.TrailingZeros8(mask), k)
		mask &= mask - 1
	}
	return v
}

func unrank(v, k int) byte {
	var mask byte
	i := 7
	for ; k > 0; k-- {
		for choose(i, k) > v {
			i--
		}
		v -= choose(i, k)
		mask |= 1 << i
		i--
	}
	return mask
}

func (w *writer) header4(mask byte) {
	switch bits.OnesCount8(mask) {
	case 0:
		w.put(8, 4)
	case 1:
		w.put(20+bits.TrailingZeros8(mask), 5)
	case 2:
		w.put(24+rank(mask), 5)
	case 3:
		w.put(bits.TrailingZeros8(^mask), 3)
	case 4:
		w.put(9, 4)
	}
}

func (r *reader) header4() (byte, bool) {
	h := r.get(3)
	if h < 4 {
		return 15 &^ (1 << h), true
	}
	if h == 4 {
		return byte(15 * r.get(1)), true
	}
	v := h<<2 | r.get(2)
	switch {
	case v < 24:
		return 1 << (v - 20), true
	case v < 30:
		return unrank(v-24, 2), true
	default:
		return 0, false
	}
}

func (w *writer) header8(mask byte) {
	switch bits.OnesCount8(mask) {
	case 8:
		w.put(0, 4)
	case 3:
		w.put(8+rank(mask), 7)
	case 6:
		w.put(64+rank(^mask), 7)
	case 0:
		w.put(92, 7)
	case 7:
		w.put(93*4+bits.TrailingZeros8(^mask), 9)
	default:
		w.put(3<<8|int(mask), 10)
	}
}

func (r *reader) header8() (byte, bool) {
	h := r.get(4)
	if h == 0 {
		return 255, true
	}
	v := h<<3 | r.get(3)
	switch {
	case v < 64:
		return unrank(v-8, 3), true
	case v < 92:
		return ^unrank(v-64, 2), true
	case v == 92:
		return 0, true
	case v < 95:
		return 255 &^ (1 << ((v-93)*4 + r.get(2))), true
	case v == 95:
		return 0, false
	default:
		mask := byte(v<<3 | r.get(3))
		switch bits.OnesCount8(mask) {
		case 1, 2, 4, 5:
			return mask, true
		default:
			return 0, false
		}
	}
}
