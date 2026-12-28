//go:build !armprobe || (emitprobe && reclaimprobe && pairs512probe && threadprobe && reedprobe && ribbonprobe && sproutprobe && quadsprobe && tilesprobe && biasprobe && arborprobe && turnsprobe && alternatingprobe && octetprobe && rotorprobe && twinsprobe)

package indexpanel

import (
	"encoding/binary"
	"fmatrix/internal/arbor"
)

// Emit owns its packed schedule. The host packet is never read by Mul4.
// Slots are reused only across completed output stages.
type Emit struct {
	data     []byte
	m, start int
	half     bool
}

func (p *Emit) Bytes() int        { return len(p.data) }
func (p *Emit) BackingBytes() int { return cap(p.data) }
func (p *Emit) WorkLen4() int     { return 2 * (129 + int(binary.LittleEndian.Uint16(p.data))) }

// PackEmit verifies the complete left-specific schedule before building
// either of the internal readers. Both readers take exactly the same packet.
func PackEmit(a []int8, m, k int, r *arbor.Recipe, packet []byte, half bool) (*Emit, error) {
	if k != 128 || !validateEmit(a, m, r, packet) {
		return nil, ErrShape
	}
	return makeEmit(encodeEmit(r, packet, half), m, half), nil
}

// PackEmitGlobal is the one-stage 512-slot control with the same wide
// positions and the same reader as PackEmit(..., true).
func PackEmitGlobal(a []int8, m, k int, r *arbor.Recipe, extra []byte, hint int) (*Emit, error) {
	if k != 128 {
		return nil, ErrShape
	}
	data, err := encodeEmitGlobal(a, m, r, extra, hint)
	if err != nil {
		return nil, err
	}
	return makeEmit(data, m, true), nil
}

func makeEmit(data []byte, m int, half bool) *Emit {
	d := int(binary.LittleEndian.Uint16(data))
	return &Emit{data, m, (21 + 2*d) &^ 3, half}
}

func (p *Emit) Mul4(dst []int32, b []int8, w []uint32) error {
	if p == nil || p.m <= 0 || len(dst) != 4*p.m || len(b) != 512 || len(w) < p.WorkLen4() {
		return ErrShape
	}
	if !p.emitNative(dst, b, w) {
		p.emitGo(dst, b, w)
	}
	return nil
}

func (p *Emit) emitGo(dst []int32, b []int8, w []uint32) {
	var origin uint64
	for i := range 128 {
		v := codeInput(b, i, false)
		if p.data[2+i/8]>>(i&7)&1 != 0 {
			origin = roundAdd(origin, v, false)
			v = altMinus(v)
		}
		putRoundEntry(w, i+1, v)
	}
	putRoundEntry(w, 0, origin)
	for j := range int(binary.LittleEndian.Uint16(p.data)) {
		x, y := p.data[18+2*j], p.data[19+2*j]
		putRoundEntry(w, 129+j, roundAdd(roundEntry(w, 1+int(x)), roundEntry(w, 1+int(y)), false))
	}
	v := reader512{p.data, p.start, len(p.data), w}
	for stages := v.back()<<8 | v.back(); stages > 0; stages-- {
		delta, groups := v.back(), v.back()
		v.lo = (v.lo + 3) &^ 3
		for range delta {
			x, y, z := p.data[v.lo], p.data[v.lo+1], p.data[v.lo+2]
			putRoundEntry(w, int(z), roundAdd(roundEntry(w, int(x)), roundEntry(w, int(y)), false))
			v.lo += 3
		}
		v.lo = (v.lo + 3) &^ 3
		for range groups {
			t, n := v.back(), v.back()+1
			if !p.half {
				t = 128 - t
			}
			for range n {
				var pos int
				var acc uint64
				if !p.half && (t == 1 || t == 2) {
					word := v.word()
					pos = int(word >> 16)
					acc = roundAdd(origin, roundEntry(w, int(byte(word))), false)
					if t == 2 {
						acc = roundAdd(acc, roundEntry(w, int(byte(word>>8))), false)
					}
				} else {
					pos = v.back()<<8 | v.back()
					if p.half {
						acc = v.wide(t)
					} else {
						acc = origin
						v.lo += (-t) & 3
						for _, id := range p.data[v.lo : v.lo+t] {
							acc = roundAdd(acc, roundEntry(w, int(id)), false)
						}
						v.lo += t
					}
				}
				projectStore(dst[4*pos:], acc)
			}
		}
	}
	if v.lo != v.hi {
		panic("emit framing")
	}
}
