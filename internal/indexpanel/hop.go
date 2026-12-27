//go:build !armprobe || (cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && hopprobe)

package indexpanel

import "encoding/binary"

// HopMode changes the addresses, never the subset sums in the table.
type HopMode byte

const (
	HopStep    HopMode = iota // one offset per table
	HopLead                   // same offsets, alternating between two halves
	HopDelta                  // differences between consecutive global offsets
	HopPair                   // independent differences within each half
	HopAddress                // absolute byte offsets, little endian uint16
)

type HopPlan struct {
	m, width, groups int
	mode             HopMode
	code             []byte
}

// PackHop encodes an m by 128 binary matrix. All entries are 8 bytes.
// Tables have 2^width entries except the last, which is never larger.
// A difference is at most 2^(width+1)-1, hence the width-7 limit on
// delta modes. At width 4 even the byte difference fits in uint8.
func PackHop(a []int8, m, width int, mode HopMode) (*HopPlan, error) {
	if m <= 0 || m > len(a)/128 || len(a) != 128*m || mode > HopAddress ||
		(width != 4 && width != 6 && width != 7 && width != 8) ||
		(width == 8 && (mode == HopDelta || mode == HopPair)) {
		return nil, ErrShape
	}
	n := (127 / width) + 1
	length := m * n
	if mode == HopAddress {
		length *= 2
	}
	p := &HopPlan{m, width, n, mode, make([]byte, length)}
	split := mode == HopPair || mode == HopLead
	delta := mode == HopPair || mode == HopDelta
	pos := 0
	for i := range m {
		prev := [2]int{0, ((n + 1) / 2) << width}
		for j := range n {
			g, lane := j, 0
			if split {
				lane = j & 1
				g = j/2 + lane*((n+1)/2)
			}
			start := g * width
			row := a[i*128 : (i+1)*128]
			x := 0
			for d, b := range row[start:min(start+width, 128)] {
				if uint8(b) > 1 {
					return nil, ErrShape
				}
				x |= int(b) << d
			}
			if mode == HopAddress {
				binary.LittleEndian.PutUint16(p.code[pos:], uint16(8*((g<<width)+x)))
				pos += 2
				continue
			}
			if delta {
				here := (g << width) + x
				x = here - prev[lane]
				prev[lane] = here
			}
			if width == 4 {
				x *= 8
			}
			p.code[pos] = byte(x)
			pos++
		}
	}
	return p, nil
}

func (p *HopPlan) Bytes() int { return len(p.code) }
func (p *HopPlan) WorkLen4() int {
	full := p.groups - 1
	return 2 * ((full << p.width) + (1 << (128 - full*p.width)))
}

// Mul4 rebuilds the right tables on every invocation. Each output is
// a sum of at most 128 signed bytes, safe for 16-bit lane addition.
func (p *HopPlan) Mul4(dst []int32, b []int8, w []uint32) error {
	if p == nil || p.m < 1 || len(dst) != p.m*4 || len(b) != 512 || len(w) < p.WorkLen4() {
		return ErrShape
	}
	if p.nativeHop(dst, b, w) {
		return nil
	}
	for g := range p.groups {
		var terms [8]uint64
		l := min(p.width, 128-g*p.width)
		for j := range l {
			terms[j] = codeInput(b, g*p.width+j, false)
		}
		roundBlockGo(w[(2*g)<<p.width:], 0, terms[:l], false)
	}
	at := 0
	half := ((p.groups + 1) / 2) << p.width
	for i := range p.m {
		cursor := [2]int{0, half}
		var v uint64
		for j := range p.groups {
			var idx int
			if p.mode == HopAddress {
				idx = int(binary.LittleEndian.Uint16(p.code[at:])) / 8
				at += 2
			} else {
				x := int(p.code[at])
				at++
				if p.width == 4 {
					x >>= 3
				}
				lane := 0
				if p.mode == HopPair || p.mode == HopLead {
					lane = j & 1
				}
				idx = cursor[lane] + x
				if p.mode == HopDelta || p.mode == HopPair {
					cursor[lane] = idx
				} else {
					cursor[lane] += 1 << p.width
				}
			}
			v = roundAdd(v, roundEntry(w, idx), false)
		}
		projectStore(dst[i*4:], v)
	}
	return nil
}
