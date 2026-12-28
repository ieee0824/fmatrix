//go:build !armprobe || (overlapprobe && turnsprobe && alternatingprobe && octetprobe && rotorprobe && twinsprobe)

package indexpanel

import "encoding/binary"

type WindowMode byte

const (
	WindowAligned WindowMode = iota
	WindowTuned
	WindowBook
	WindowNine
	WindowStagger
	WindowEndpoint
)

type SignedWindow struct {
	m, k int
	mode WindowMode
	data []byte
}

// The only initial state that can suppress the last transition is the
// last input bit. Complementing the row gives precisely those transitions.
func windowMark(row []byte, k int, mode WindowMode) (turnParts, byte) {
	if mode != WindowEndpoint || row[(k-1)/8]&(1<<((k-1)&7)) == 0 {
		return turnMark(row), 0
	}
	var inv [16]byte
	for i, x := range row {
		inv[i] = ^x
	}
	if k&7 != 0 {
		inv[len(row)-1] &= 1<<(k&7) - 1
	}
	return turnMark(inv[:len(row)]), 128
}

func windowSize(n int) byte  { return byte(n>>2 | (n&3)<<5) }
func windowCount(b byte) int { return int(b&31)*4 + int(b>>5&3) }

// Store one stream from each end. Full words at the low end stay
// naturally aligned even when the preceding row has an odd length.
type windowWriter struct {
	dst    []byte
	lo, hi int
}

func (w *windowWriter) group(x []byte, flag byte) {
	w.hi--
	w.dst[w.hi] = windowSize(len(x)) | flag
	r := len(x) & 3
	for _, v := range x[:r] {
		w.hi--
		w.dst[w.hi] = v
	}
	w.lo += copy(w.dst[w.lo:], x[r:])
}

func (w *windowWriter) write(v *turnParts, k int, mode WindowMode, start byte) {
	var buf [66]byte
	if mode < WindowNine {
		n := v.emit(buf[:], k, TurnSigned)
		if mode != WindowAligned {
			v.tune(buf[:n], k)
		}
		at := 2 + int(buf[0])
		w.group(buf[2:at], 0)
		w.group(buf[at:n], 0)
		return
	}
	n := v.emit(buf[:], k, TurnOrder)
	s := start
	for i, c := range buf[1:n] {
		// The type of the current term toggles the sign of the next.
		s ^= c & 128
		buf[i+1] = c&127 | s
	}
	w.group(buf[1:n], start)
}

// The dictionary is appended at the high end so it never displaces a
// word. A trailing zero uint16 keeps the direct encoding on overflow.
func windowBook(data []byte, m int) []byte {
	var codes [65 * 65]uint16
	var book [512]byte
	hi, n := len(data), 0
	for range m {
		p := data[hi-1]
		hi -= 1 + int(p>>5)
		q := data[hi-1]
		hi -= 1 + int(q>>5)
		j := 65*windowCount(p) + windowCount(q)
		if codes[j] == 0 {
			if n == 256 {
				out := make([]byte, len(data)+2)
				copy(out, data)
				return out
			}
			book[2*n], book[2*n+1] = p, q
			n++
			codes[j] = uint16(n)
		}
	}
	out := make([]byte, len(data)-m+2*n+2)
	at := len(data) - m
	copy(out[at:], book[:2*n])
	binary.LittleEndian.PutUint16(out[at+2*n:], uint16(n))
	copy(out[:hi], data[:hi])
	hi = len(data)
	for range m {
		p := data[hi-1]
		r := int(p >> 5)
		q := data[hi-2-r]
		d := int(q >> 5)
		at--
		out[at] = byte(codes[65*windowCount(p)+windowCount(q)] - 1)
		at -= r
		copy(out[at:at+r], data[hi-r-1:hi-1])
		hi -= r + 2
		at -= d
		copy(out[at:at+d], data[hi-d:hi])
		hi -= d
	}
	return out
}

func PackSignedWindow(a []int8, m, k int, mode WindowMode) (*SignedWindow, error) {
	if k < 1 || k > 128 || m < 1 || m > len(a)/k || len(a) != m*k || mode > WindowEndpoint ||
		m > (int(^uint(0)>>1)-514)/(k+3) {
		return nil, ErrShape
	}
	var rows []byte
	if k%8 == 0 {
		var err error
		rows, err = packOctets(a, m, k, false, true)
		if err != nil {
			return nil, err
		}
	} else {
		p, e := PackBinaryLUT(a, m, k, 8)
		if e != nil {
			return nil, e
		}
		rows = p.rows
	}
	step := (k + 7) / 8
	n := m
	if mode < WindowNine {
		n += m
	}
	for r := rows; len(r) > 0; r = r[step:] {
		v, _ := windowMark(r[:step], k, mode)
		n += v.plus + v.minus
	}
	out := windowWriter{make([]byte, n), 0, n}
	for r := rows; len(r) > 0; r = r[step:] {
		v, h := windowMark(r[:step], k, mode)
		out.write(&v, k, mode, h)
	}
	if out.lo != out.hi || out.lo&3 != 0 {
		return nil, ErrShape
	}
	if mode == WindowBook {
		out.dst = windowBook(out.dst, m)
	}
	return &SignedWindow{m, k, mode, out.dst}, nil
}

func (p *SignedWindow) Bytes() int { return len(p.data) }
func (p *SignedWindow) WorkLen4() int {
	if p.mode < WindowNine {
		return 2 * (2*p.k - 1)
	}
	return 8 * p.k
}

func (p *SignedWindow) streams() (data, book []byte) {
	data = p.data
	if p.mode == WindowBook {
		hi := len(data) - 2
		start := hi - 2*int(binary.LittleEndian.Uint16(data[hi:]))
		book, data = data[start:hi], data[:start]
	}
	return
}

func (p *SignedWindow) Mul4(dst []int32, b []int8, w []uint32) error {
	if p == nil || p.m < 1 || len(dst) != 4*p.m || len(b) != 4*p.k || len(w) < p.WorkLen4() {
		return ErrShape
	}
	data, book := p.streams()
	if p.nativeWindow(dst, b, w, data, book) {
		return nil
	}
	var prefix uint64
	for j := range p.k {
		x := codeInput(b, j, false)
		prefix = roundAdd(prefix, x, false)
		if p.mode < WindowNine {
			putRoundEntry(w, j, x)
			if j > 0 {
				putRoundEntry(w, p.k+j-1, prefix)
			}
		} else {
			putRoundEntry(w, 2*j, x)
			putRoundEntry(w, 2*j+1, altMinus(prefix))
			putRoundEntry(w, 2*p.k+2*j, prefix)
			putRoundEntry(w, 2*p.k+2*j+1, altMinus(x))
		}
	}
	groups := 1
	if p.mode < WindowNine {
		groups = 2
	}
	hi, lo := len(data), 0
	for i := range p.m {
		var sum uint64
		index := 0
		if len(book) > 0 {
			hi--
			index = 2 * int(data[hi])
		}
		for group := range groups {
			var h byte
			if len(book) > 0 {
				h = book[index+group]
			} else {
				hi--
				h = data[hi]
			}
			state := int(h >> 7)
			if state != 0 {
				sum = prefix
			}
			for j := range windowCount(h) {
				var x byte
				if j < int(h>>5&3) {
					hi--
					x = data[hi]
				} else {
					x = data[lo]
					lo++
				}
				id := int(x)
				if groups == 1 {
					next := id >> 7
					id = 2*(id&127) + next*(2*p.k) + state
					state = next
				}
				val := roundEntry(w, id)
				if group == 1 {
					val = altMinus(val)
				}
				sum = roundAdd(sum, val, false)
			}
		}
		projectStore(dst[4*i:], sum)
	}
	if hi != lo {
		return ErrShape
	}
	return nil
}
