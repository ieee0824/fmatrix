//go:build !armprobe || (openingprobe && octetprobe && rotorprobe && twinsprobe)

package indexpanel

import (
	"encoding/binary"
	"math/bits"
	"unsafe"
)

// Opening consumes a borrowed binary matrix while computing one product.
// All modes re-read and validate every input byte on every call to Mul4.
type OpeningMode byte

const (
	Stream4 OpeningMode = iota
	Keep4
	Stream8
	StreamSparse
)

type Opening struct {
	src   []int8
	rows  []byte
	m     int
	mode  OpeningMode
	ready bool
}

func BindOpening(a []int8, m, k int, mode OpeningMode) (*Opening, error) {
	if k != 128 || mode > StreamSparse || m <= 0 || m > int(^uint(0)>>1)/144 || len(a) != m*k {
		return nil, ErrShape
	}
	p := &Opening{src: a, m: m, mode: mode}
	if mode == Keep4 {
		p.rows = make([]byte, 16*m)
	}
	return p, nil
}

// Bytes includes the borrowed source. Retained reports just the result
// of packing, once the owner can release that source.
func (p *Opening) Bytes() int { return len(p.src) + len(p.rows) }

func (p *Opening) WorkLen4() int {
	switch p.mode {
	case StreamSparse:
		return 0
	case Stream8:
		return 8192
	default:
		return 1024
	}
}

// Retained borrows the saved rows until the next Mul4 on p.
// There is no second scan or copy of either representation.
func (p *Opening) Retained() (*TwinPlan, error) {
	if p == nil || p.mode != Keep4 || !p.ready {
		return nil, ErrShape
	}
	return &TwinPlan{m: p.m, full: &BinaryLUT{m: p.m, k: 128, width: 4, rows: p.rows}}, nil
}

// A non-binary byte invalidates both results. Ignore dst on error.
func (p *Opening) Mul4(dst []int32, b []int8, w []uint32) error {
	if p == nil {
		return ErrShape
	}
	p.ready = false
	if p.m <= 0 || len(dst) != 4*p.m || len(b) != 512 || len(w) < p.WorkLen4() {
		return ErrShape
	}
	width := 4
	if p.mode == Stream8 {
		width = 8
	}
	check, ok := p.nativeOpening(dst, b, w, width)
	if !ok {
		check = p.openGo(dst, b, w, width)
	}
	if check&0xfefefefe != 0 {
		return ErrShape
	}
	p.ready = true
	return nil
}

func (p *Opening) openGo(dst []int32, b []int8, w []uint32, width int) uint32 {
	in := unsafe.Slice((*byte)(unsafe.Pointer(&p.src[0])), len(p.src))
	var check uint32
	if p.mode == StreamSparse {
		for i := range p.m {
			var sum uint64
			for j := 0; j < 128; j += 4 {
				x := binary.LittleEndian.Uint32(in)
				in = in[4:]
				check |= x
				for ; x != 0; x &= x - 1 {
					sum = roundAdd(sum, codeInput(b, j+bits.TrailingZeros32(x)/8, false), false)
				}
			}
			projectStore(dst[4*i:], sum)
		}
		return check
	}
	for g := range 128 / width {
		var terms [8]uint64
		for j := range width {
			terms[j] = codeInput(b, g*width+j, false)
		}
		roundBlockGo(w[2*g<<width:], 0, terms[:width], false)
	}
	for i := range p.m {
		var sum uint64
		for j := range 16 {
			x, y := binary.LittleEndian.Uint32(in), binary.LittleEndian.Uint32(in[4:])
			in = in[8:]
			check |= x | y
			v := int((x | y<<4) * 0x01020408 >> 24)
			if p.mode == Keep4 {
				p.rows[16*i+j] = byte(v)
			}
			if width == 8 {
				sum = roundAdd(sum, roundEntry(w, 256*j+v), false)
			} else {
				sum = roundAdd(sum, roundEntry(w, 32*j+(v&15)), false)
				sum = roundAdd(sum, roundEntry(w, 32*j+16+(v>>4)), false)
			}
		}
		projectStore(dst[4*i:], sum)
	}
	return check
}
