package main

// Eight triples and a middle-digit check. If two candidate carry
// vectors agree on the check, then
//
//	c*d0-a0 + w*(c*d1-a1) = 0
//
// with |a0|,|d0| < 27, |a1|,|d1| < 243. Keep the first 27
// multiples of c at circular distance at least 27 modulo w.
// In this range of c the condition is necessary as well.
func weSeparated(c, w int) bool {
	if c < 243 || c > 485 || w < 729 {
		return false
	}
	for i := 1; i < 27; i++ {
		r := i * c % w
		if min(r, w-r) < 27 {
			return false
		}
	}
	return true
}

// If blind, cover even a fully dense row. The usual choice instead
// needs at most 857 nonzero values in the left row. The integer
// condition for c is floor(5*c/2)-3 >= k. For b take the next even
// value. All depths below 800 share the tables for depth 800.
func weRule(k int, blind bool) scaledRule {
	if k < 1 || k > 1152 {
		panic("byte check depth")
	}
	if !blind {
		return scaledChoice(1024, false)
	}
	c := (2*max(800, k) + 10) / 5
	w := 729
	for !weSeparated(c, w) {
		w++
		if w > 860 {
			panic("missing check spacing")
		}
	}
	v := scaledRule{b: (c + 1) &^ 1, c: c, p: 3, q: 3, g: 8, split: 3}
	v.weights = [16]int{1, 3, 9, w, 3 * w, 9 * w, 27 * w, 81 * w}
	return v
}

type weKind uint8

const (
	weSeven  weKind = iota // seven additions and no padding
	wePadded               // same seven with a dedicated fifth byte
	weFlat                 // depth one, 5 bytes per group
	weFlat8                // depth one, 11 bytes per two groups
	wePlanes               // five lanes of each digit position
)

func (f weKind) stride(q int) int {
	if q < 1 || q > 1<<15 {
		panic("byte layout width")
	}
	switch f {
	case weSeven, wePlanes:
		if q%5 != 0 {
			panic("incomplete five-lane block")
		}
		return 24 * (q / 5)
	case wePadded, weFlat:
		return 5 * q
	case weFlat8:
		if q%2 != 0 {
			panic("incomplete two-lane block")
		}
		return 11 * (q / 2)
	}
	panic("byte layout")
}

type weAddress struct{ at, digit int }

// The last argument is 0 for the low, 1 for the middle and 2 for
// the high digit. This map is used only for storage and exact retries.
// The fast table readers do not walk it.
func (f weKind) address(q, lane, pos, digit int) weAddress {
	switch f {
	case weSeven, wePadded:
		start := 4 * lane
		if f == wePadded {
			start = 5 * lane
		}
		if pos < 4 {
			return weAddress{start + pos, digit}
		}
		if digit != 0 {
			return weAddress{start + pos - 4, digit + 2}
		}
		if f == wePadded {
			return weAddress{start + 4, pos - 4}
		}
		return weAddress{4*q + 4*(lane/5) + pos - 4, lane % 5}
	case weFlat:
		at, half, i := 5*lane, pos/4, pos%4
		if digit == 1 {
			return weAddress{at + half, i}
		}
		if i == 0 {
			if digit == 0 {
				return weAddress{at + half, 4}
			}
			return weAddress{at + 2 + half, 4}
		}
		return weAddress{at + 1 + i, 2*half + digit/2}
	case weFlat8:
		at := 5 * lane
		if pos == 0 {
			return weAddress{at, digit}
		}
		if digit == 1 {
			if pos < 3 {
				return weAddress{at, 2 + pos}
			}
			return weAddress{at + 1, pos - 3}
		}
		if pos == 7 {
			return weAddress{5*q + lane/2, 2*(lane%2) + digit/2}
		}
		return weAddress{at + 2 + (pos-1)/2, 2*((pos-1)%2) + digit/2}
	case wePlanes:
		return weAddress{24*(lane/5) + 3*pos + digit, lane % 5}
	}
	panic("unknown byte placement")
}

// Pack exactly one right row. A zero trit fills any unused slots.
func (f weKind) store(dst []byte, src []int8, q int) {
	power := [5]int{1, 3, 9, 27, 81}
	dst = dst[:f.stride(q)]
	for i := range dst {
		dst[i] = 121
	}
	for d := range 3 {
		for i := range 8 {
			for lane, x := range src[(8*d+i)*q:][:q] {
				p := f.address(q, lane, i, d)
				dst[p.at] = byte(int(dst[p.at]) + int(x)*power[p.digit])
			}
		}
	}
}

// Directly recover only an uncertain triple. All three integer
// digits fit in one signed 64-bit dot, even at the maximum depth.
func (f weKind) direct(left []byte, start, k int, right []byte, q, lane, pos int) (x, w, y int) {
	a, b, c := f.address(q, lane, pos, 0), f.address(q, lane, pos, 1), f.address(q, lane, pos, 2)
	stride := f.stride(q)
	var s int64
	for l := range k {
		i := start + l
		u := int64(tritTable[left[i/5]][i%5])
		row := right[l*stride:]
		low := int64(tritTable[row[a.at]][a.digit])
		mid := int64(tritTable[row[b.at]][b.digit])
		high := int64(tritTable[row[c.at]][c.digit])
		s += u * (low + (mid << 12) + (high << 24))
	}
	x = int((s+2048)&4095) - 2048
	s = (s + 2048) >> 12
	w = int((s+2048)&4095) - 2048
	y = int((s + 2048) >> 12)
	return
}

type weRetry struct{ alerts, main, check, redo, lanes int }

// Replace just the nonfinite triples and check the remaining candidates
// once more in integer arithmetic. If the check is lost or disagrees,
// also recover the other triples in that lane from the stored bytes.
func (f weKind) retry(v *scaledRule, left []byte, start, k int, right []byte, q, lane int, src, dst []float32, st *weRetry) {
	st.alerts++
	h := 8 * q
	check := src[h+lane]
	ok := scaledFinite(check)
	sum := 0
	if ok {
		sum = int(check * scaledBack)
	} else {
		st.check++
	}
	recoverAt := func(pos int) {
		i := pos*q + lane
		x, w, y := f.direct(left, start, k, right, q, lane, pos)
		dst[i], dst[h+i], dst[2*h+i] = float32(x), float32(w), float32(y)
		st.redo++
	}
	for pos := range 8 {
		i := pos*q + lane
		if !scaledFinite(src[i]) {
			st.main++
			recoverAt(pos)
		}
		if ok {
			sum -= v.weights[pos] * int(dst[h+i])
		}
	}
	if !ok || sum != 0 {
		st.lanes++
		for pos := range 8 {
			if scaledFinite(src[pos*q+lane]) {
				recoverAt(pos)
			}
		}
	}
}
