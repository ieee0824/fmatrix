//go:build !armprobe || (tritprobe && code16probe && statesprobe)

package indexpanel

import "encoding/binary"

func tritMinus(x uint64) uint64 { return roundAdd(^x, 0x0001000100010001, false) }

func (p *Trit) Mul4(dst []int32, b []int8, w []uint32) error {
	if p == nil || p.m < 1 || len(dst) != 4*p.m || len(b) != 512 || len(w) < p.WorkLen4() {
		return ErrShape
	}
	if p.tritNative(dst, b, w) {
		return nil
	}
	p.tritGo(dst, b, w)
	return nil
}

func (p *Trit) tritGo(dst []int32, b []int8, w []uint32) {
	data := p.data
	mode := p.table()
	if mode >= 0 {
		for j := range 128 {
			x := codeInput(b, j, false)
			at := j << mode
			putRoundEntry(w, at, x)
			if mode != 0 {
				putRoundEntry(w, at+1, tritMinus(x))
			}
			if mode == 2 {
				twice := roundAdd(x, x, false)
				putRoundEntry(w, at+2, twice)
				putRoundEntry(w, at+3, tritMinus(twice))
			}
		}
	}
	lo, hi := 0, len(data)
	switch {
	case p.mode == TritRaw:
		for i := range p.m {
			u, v := 128-int(data[lo]), 128-int(data[lo+1])
			lo += 2
			var x uint64
			for _, j := range data[lo : lo+u] {
				x = roundAdd(x, codeInput(b, int(j), false), false)
			}
			x = tritMinus(x)
			lo += u
			for _, j := range data[lo : lo+v] {
				x = roundAdd(x, codeInput(b, int(j), false), false)
			}
			lo += v
			projectStore(dst[4*i:], x)
		}
	case p.mode < TritStraight:
		for i := range p.m {
			var x uint64
			parts := 1
			if p.mode == TritSplit {
				parts = 2
			}
			for j := range parts {
				hi--
				n := 128 - int(data[hi])
				if n < 0 {
					n += 127
					hi--
					pos := 4 * (i - int(data[hi]) - 1)
					for k := range 4 {
						x |= uint64(uint16(dst[pos+k])) << (16 * k)
					}
				}
				for range n {
					v := roundEntry(w, int(binary.LittleEndian.Uint16(data[lo:]))>>3)
					if j == 1 {
						v = tritMinus(v)
					}
					x = roundAdd(x, v, false)
					lo += 2
				}
			}
			projectStore(dst[4*i:], x)
		}
	default:
		var x uint64
		n := int(binary.LittleEndian.Uint16(data))
		lo = 2
		end := hi
		hi -= n
		for range n {
			code := binary.LittleEndian.Uint16(data[lo:])
			if code&0x8000 != 0 {
				x = 0
			} else if code&0x4000 != 0 {
				x = tritMinus(x)
			}
			end--
			for range 128 - int(data[end]) {
				hi -= 2
				v := roundEntry(w, int(binary.LittleEndian.Uint16(data[hi:]))>>3)
				x = roundAdd(x, v, false)
			}
			for {
				code = binary.LittleEndian.Uint16(data[lo:])
				lo += 2
				projectStore(dst[4*int(code&8191):], x)
				if code&8192 == 0 {
					break
				}
			}
		}
	}
	if lo != hi {
		panic("ternary framing")
	}
}
