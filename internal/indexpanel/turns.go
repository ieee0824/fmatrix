//go:build !armprobe || (turnsprobe && alternatingprobe && octetprobe && rotorprobe && twinsprobe)

package indexpanel

import (
	"encoding/binary"
	"math/bits"
)

type TurnMode byte

const (
	TurnSigned TurnMode = iota // two counts, one signless table
	TurnOrder                  // decreasing column order, derive signs from preceding endpoints
	TurnPlain                  // same correction loop as TurnFlip, never invert
	TurnFlip                   // allow the complement and subtract once at the end
)

type Turns struct {
	core Alternating
	mode TurnMode
}

type turnParts struct {
	raw, ends, singles [4]uint32
	plus, minus        int
}

// d contains the edges where adjacent bits change, with one trailing
// zero at column k. Adding the starts of even-start runs propagates a
// carry through just those runs. Within d the following XOR therefore
// selects offsets 1,3,... relative to every run, regardless of its start.
func turnMark(src []byte) (v turnParts) {
	var d [4]uint32
	n := (len(src) + 3) / 4
	i := 0
	for ; len(src) >= 4; i++ {
		v.raw[i] = binary.LittleEndian.Uint32(src)
		src = src[4:]
	}
	for j, b := range src {
		v.raw[i] |= uint32(b) << (8 * j)
	}
	var next uint32
	for j := n - 1; j >= 0; j-- {
		w := v.raw[j]
		d[j] = w ^ (w>>1 | next<<31)
		next = w
	}
	var carry, prev uint32
	for j := range n {
		w := d[j]
		starts := w &^ (w<<1 | prev>>31)
		u, c := bits.Add32(w, starts&0x55555555, carry)
		v.singles[j] = (u ^ 0xaaaaaaaa) & w
		carry, prev = c, w
	}
	next = 0
	for j := n - 1; j >= 0; j-- {
		s := v.singles[j]
		v.ends[j] = d[j] &^ (s | s>>1 | next<<31)
		all := v.ends[j] | s
		v.plus += bits.OnesCount32(all & v.raw[j])
		v.minus += bits.OnesCount32(all &^ v.raw[j])
		next = s
	}
	return v
}

func (v *turnParts) emit(out []byte, k int, mode TurnMode) int {
	at, neg := 1, 0
	n := v.plus + v.minus
	out[0] = byte(n)
	if mode == TurnSigned {
		out[0], out[1] = byte(v.plus), byte(v.minus)
		at, neg = 2, 2+v.plus
	}
	for j := (k - 1) / 32; j >= 0; j-- {
		for mask := v.ends[j] | v.singles[j]; mask != 0; {
			b := 31 - bits.LeadingZeros32(mask)
			flag := uint32(1) << b
			mask &^= flag
			i := 32*j + b
			if v.ends[j]&flag != 0 {
				if mode == TurnSigned {
					i = altPositive(k, i)
				} else {
					i |= 128
				}
			}
			if mode == TurnSigned && v.raw[j]&flag == 0 {
				out[neg] = byte(i)
				neg++
			} else {
				out[at] = byte(i)
				at++
			}
		}
	}
	return max(at, neg)
}

// A complemented final partial byte must not turn on the padding.
func turnOrientation(src []byte, k int, mode TurnMode) (altMarks, byte) {
	a := altMark(src, AltShared)
	if mode == TurnFlip {
		var y [16]byte
		for i, b := range src {
			y[i] = ^b
		}
		if k%8 != 0 {
			y[len(src)-1] &= byte(1<<(k%8) - 1)
		}
		b := altMark(y[:len(src)], AltShared)
		if b.np+b.nn+b.ns < a.np+a.nn+a.ns {
			return b, 128
		}
	}
	return a, 0
}

func PackTurns(a []int8, m, k int, mode TurnMode) (*Turns, error) {
	if k < 1 || k > 128 || m <= 0 || m > len(a)/k || len(a) != m*k || m > int(^uint(0)>>1)/(k+3) || mode > TurnFlip {
		return nil, ErrShape
	}
	var rows []byte
	if k%8 == 0 {
		var e error
		rows, e = packOctets(a, m, k, false, true)
		if e != nil {
			return nil, e
		}
	} else {
		p, e := PackBinaryLUT(a, m, k, 8)
		if e != nil {
			return nil, e
		}
		rows = p.rows
	}
	step := (k + 7) / 8
	p := &Turns{mode: mode, core: Alternating{m: m, k: k, mode: AltShared}}
	size := m
	if mode == TurnSigned {
		p.core.mode = AltSplit
		size += m
	}
	for s := rows; len(s) > 0; s = s[step:] {
		if mode <= TurnOrder {
			v := turnMark(s[:step])
			size += v.plus + v.minus
		} else {
			v, _ := turnOrientation(s[:step], k, mode)
			size += v.np + v.nn + v.ns
		}
	}
	data := make([]byte, size)
	at := 0
	for s := rows; len(s) > 0; s = s[step:] {
		if mode <= TurnOrder {
			v := turnMark(s[:step])
			at += v.emit(data[at:], k, mode)
		} else {
			v, flag := turnOrientation(s[:step], k, mode)
			n := v.appendRow(data[at:], k, AltShared)
			data[at] |= flag
			at += n
		}
	}
	if at != size {
		return nil, ErrShape
	}
	p.core.data = data
	return p, nil
}

func (p *Turns) Bytes() int { return p.core.Bytes() }
func (p *Turns) WorkLen4() int {
	if p.mode == TurnOrder {
		return 8 * p.core.k
	}
	return p.core.WorkLen4()
}

func (p *Turns) Mul4(dst []int32, b []int8, w []uint32) error {
	if p == nil || p.core.m <= 0 || len(dst) != 4*p.core.m || len(b) != 4*p.core.k || len(w) < p.WorkLen4() {
		return ErrShape
	}
	if p.mode == TurnSigned {
		return p.core.Mul4(dst, b, w)
	}
	_, even, odd := p.core.layout()
	if p.nativeTurns(dst, b, w, even, odd) {
		return nil
	}
	k := p.core.k
	if p.mode == TurnOrder {
		var prefix uint64
		for j := range k {
			x := codeInput(b, j, false)
			prefix = roundAdd(prefix, x, false)
			putRoundEntry(w, j, x)
			putRoundEntry(w, k+j, prefix)
			putRoundEntry(w, 2*k+j, altMinus(x))
			putRoundEntry(w, 3*k+j, altMinus(prefix))
		}
	} else {
		p.core.makeTable(b, w, even)
	}
	data := p.core.data
	for i := range p.core.m {
		n, flip := int(data[0]&127), data[0]>>7
		var sum uint64
		sign := 0
		for j, val := range data[1 : 1+n] {
			id := int(val)
			if p.mode == TurnOrder {
				term := id >> 7
				id = (id & 127) + k*(term+2*sign)
				sign ^= term
			} else if j&1 == 0 {
				id += even
			} else {
				id += odd
			}
			sum = roundAdd(sum, roundEntry(w, id), false)
		}
		if flip != 0 {
			sum = roundAdd(roundEntry(w, even+2*k-2), altMinus(sum), false)
		}
		projectStore(dst[4*i:], sum)
		data = data[n+1:]
	}
	return nil
}
