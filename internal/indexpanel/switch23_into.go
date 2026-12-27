//go:build !armprobe || (paintprobe && zerofastprobe && rows23probe && switch23probe && switch23intoprobe)

package indexpanel

import (
	"encoding/binary"
	"unsafe"
)

// Switch23Capacity includes one header per 32767 quartets (round up).
// A constant-width P stream attains the bound. The caller can reuse all
// space past the returned plan's Bytes() once conversion has completed.
// Invalid sizes return zero. A dense m by 128 source must fit in an int.
func Switch23Capacity(m int) int {
	if m < 1 || m > int(^uint(0)>>1)/128 {
		return 0
	}
	return 3*m + 4*((m/4+runLimit-1)/runLimit)
}

// The first two indices of each row use only seven bits. Encode the
// predecessor of state j in those two spare bits of row j. The third
// index is never modified, so occupancy can always be reread.
func putChoice(q []byte, s int) {
	q[0] = (q[0] & 127) | byte(s&1)<<7
	q[1] = (q[1] & 127) | byte(s>>1)<<7
}

func getChoice(q []byte) int { return int(q[0]>>7) | int(q[1]>>7)<<1 }
func hasExtra(q []byte) bool { return q[2]|q[5]|q[8]|q[11] != 0 }

func markSwitch23(raw []byte, mode Switch23Mode) {
	n := len(raw) / 12
	if mode == Switch23One {
		t := 0
		for i := range n {
			if hasExtra(raw[12*i:]) {
				t++
			}
		}
		label := runE
		if t > 0 {
			label = runB
			if t*16 > n*9 {
				label = runP
			}
		}
		for i := range n {
			putChoice(raw[12*i:], label)
		}
		return
	}
	fee := [...]int{0, 32, 128, 512}[mode]
	var score [3]int
	// A full m by 128 input fits in int. There are at most MaxInt/512
	// quartets and the all-P prefix costs 90 per quartet. A single final
	// change bounds every reachable score by 90*n + fee + 99.
	const infinity = int(^uint(0) >> 1)
	last := 0
	for i := range n {
		q := raw[12*i : 12*i+12]
		charge := [3]int{74, 90, 76}
		if hasExtra(q) {
			charge = [3]int{infinity, 90, 99}
		}
		prev := last
		change := score[prev] + fee
		for j, v := range score {
			s := j
			if v > change {
				s = prev
				v = change
			}
			putChoice(q[3*j:], s)
			if charge[j] == infinity {
				score[j] = infinity
			} else {
				score[j] = v + charge[j]
			}
			if j == 0 || score[j] < score[last] {
				last = j
			}
		}
	}
	for i := n - 1; i >= 0; i-- {
		q := raw[12*i:]
		prev := getChoice(q[3*last:])
		putChoice(q, last)
		last = prev
	}
}

// Nonzero bytes are decoded in address order on either endianness. Test
// two aligned words at once, then visit individual bytes only in chunks
// with a nonzero. The unaligned path makes no word loads.
func readSwitch23Chunk(row *[128]int8) ([3]byte, bool) {
	if uintptr(unsafe.Pointer(row))&3 != 0 {
		return read23(row[:])
	}
	words := (*[32]uint32)(unsafe.Pointer(row))
	var r [3]byte
	n := 0
	for j := 0; j < 32; j += 2 {
		if words[j]|words[j+1] == 0 {
			continue
		}
		for k := 4 * j; k < 4*j+8; k++ {
			if row[k] == 0 {
				continue
			}
			if row[k] != 1 || n == 3 {
				return r, false
			}
			r[n] = byte(k)
			n++
		}
	}
	return r, n >= 2
}

// PackSwitch23Into makes one pass over a disjoint dense left operand.
// It returns a view into storage and does not retain a. Storage must
// remain unchanged while the plan is used. Failed conversion may have
// overwritten storage. There is no allocation or second record array.
func PackSwitch23Into(storage []byte, a []int8, m, k int, mode Switch23Mode) (Switch23Plan, error) {
	need := Switch23Capacity(m)
	if k != 128 || need == 0 || len(a) != 128*m || len(storage) < need || mode > Switch23DP512 {
		return Switch23Plan{}, ErrShape
	}
	out := storage[:need]
	raw := out[need-3*m:]
	for i := range m {
		r, ok := readSwitch23Chunk((*[128]int8)(a[128*i:]))
		if !ok {
			return Switch23Plan{}, ErrShape
		}
		copy(raw[3*i:], r[:])
	}
	return finishSwitch23(out, raw, m, mode), nil
}

func finishSwitch23(out, raw []byte, m int, mode Switch23Mode) Switch23Plan {
	markSwitch23(raw, mode)
	// For every completed prefix, savings of one word per short
	// quartet cover at least all changes of mode. The leading gap
	// covers the initial header and any length-limit continuations.
	at := 0
	for i := 0; i < m/4; {
		kind := getChoice(raw[12*i:])
		n, w := 0, 0
		for n < runLimit && i+n < m/4 {
			q := raw[12*(i+n):]
			if getChoice(q) != kind {
				break
			}
			if kind == runP || hasExtra(q) {
				w++
			}
			n++
		}
		h := uint32(kind) | uint32(n)<<2 | uint32(w)<<17
		// Delay the header store until the first quartet it might
		// overlap has been copied into local registers.
		header := at
		at += 4
		for end := i + n; i < end; i++ {
			tmp := [12]byte(raw[12*i:])
			for j := 0; j < 9; j += 3 {
				tmp[j] &= 127
				tmp[j+1] &= 127
			}
			if kind == runP {
				copy(out[at:], tmp[:])
				at += 12
			} else {
				for j := 0; j < 12; j += 3 {
					out[at], out[at+1] = tmp[j], tmp[j+1]
					at += 2
				}
				if hasExtra(tmp[:]) {
					out[at-8] |= 128
					out[at], out[at+1], out[at+2], out[at+3] = tmp[2], tmp[5], tmp[8], tmp[11]
					at += 4
				}
			}
		}
		binary.LittleEndian.PutUint32(out[header:], h)
	}
	at += copy(out[at:], raw[12*(m/4):])
	return Switch23Plan{m: m, code: out[:at:at]}
}
