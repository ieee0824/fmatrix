//go:build !armprobe || phaseprobe

package indexpanel

import "math/bits"

// PhaseMode selects between storing all signed atoms and a moving pair
// of central tables. All formats preserve the original output order.
type PhaseMode uint8

const (
	Resident6 PhaseMode = iota // 9,024 entries, original row order
	Stream6                    // 1,024 entries, phase tag in every word
	Plane6                     // 1,024 entries, tags transposed in blocks of 32
	Five6                      // 1,024 entries, two- or three-plane projections
	Queue6                     // same projections, references in phase order
)

type Phases struct {
	data []uint32
	mode PhaseMode
}

func (p *Phases) Bytes() int { return 4 * len(p.data) }

func (p *Phases) WorkLen4() int {
	if p.mode == Resident6 {
		return 9024 * 3 / 2
	}
	return 1024 * 3 / 2
}

// The first selected position belongs to exactly one phase. The signed
// central sums have 8 and 8 or 9 free bits. Put the shorter one first.
// A common layout handles both thresholds and either location of width 10.
type phaseLayout struct {
	x, size, left, right int
	d0, d1, outer        int
	swap                 bool
}

func phaseLeft(i int, stream bool) int {
	if i%7 == 6 || (stream && i%7 == 5) {
		return 6
	}
	return 7
}

func phaseCenter(i int, stream bool) int {
	if !stream {
		return 256 * (i + i/7)
	}
	if i%7 == 6 {
		return 512
	}
	return 256 * ((i + 1) & 1)
}

func phaseAt(i int, stream bool) phaseLayout {
	j := (i + 1) % 14
	a, b := rank5Width(i), rank5Width(j)
	p := phaseLayout{x: 128 * i / 14, size: a + b, left: phaseLeft(i, stream),
		right: 23 - b - phaseLeft(j, stream), d0: phaseCenter(i, stream), d1: phaseCenter(j, stream), swap: a == 10}
	if !stream {
		p.outer = 4096 + 2464*(i/7) + 384*(i%7)
		if i%7 == 6 {
			p.outer -= 80
		}
	} else if p.size == 18 {
		p.outer = 512
	} else {
		p.outer = 256 - min(p.d0, p.d1)
	}
	return p
}

func phaseOutside(l, r, a, b, k int) int {
	if l == 0 {
		return r
	}
	t := bits.TrailingZeros32(uint32(l))
	h := a - t
	// The first left point is mandatory. A group at distance h
	// contains 2^max(k-1,h-1) choices for all the remaining points.
	prefix := min(h-1, k)*(1<<(k-1)) + max(0, (1<<(h-1))-(1<<k))
	return (1 << b) + prefix + (l >> (t + 1)) + (r << (h - 1))
}

func phaseNumber(x int, stream bool) int {
	// Starts are [p_i-a_i,p_{i+1}-a_{i+1}). Try a_i=7,
	// then correct the one possible overstep at a_i=6.
	at := (x + 7) & 127
	i := (14*(at+1) - 1) / 128
	if at == 128*i/14 && phaseLeft(i, stream) == 6 {
		i--
	}
	return i
}

func phaseCode(x int, mask uint32, stream bool) uint32 {
	i := phaseNumber(x, stream)
	p := phaseAt(i, stream)
	// The useful arc starts no earlier than x_i-left.
	// A ten-start phase may use bit 32 before removing the left end.
	v := uint64(mask) << ((x - p.x + p.left) & 127)
	l := int(v & ((1 << p.left) - 1))
	u := uint32(v >> p.left)
	r := int(u >> p.size)
	e := phaseOutside(l, r, p.left, p.right, 24-p.size)
	if p.swap {
		u = (u>>10)&511 | (u&1023)<<9
	}
	a := u & 511
	b := (u >> 9) & ((1 << (p.size - 9)) - 1)
	s, t := a>>8, b>>(p.size-10)
	a = (a ^ -s) & 255
	b = (b ^ -t) & ((1 << (p.size - 10)) - 1)
	return a | b<<8 | uint32(e)<<17 | s<<26 | t<<27 | uint32(i)<<28
}

// PackPhases is for local degree-16 binary rows, sorted in column order.
// Each encoded word has 28 reference bits and a four-bit phase.
func PackPhases(cols []byte, m, k, d int, mode PhaseMode) (*Phases, error) {
	if k != 128 || d != 16 || mode > Queue6 || !validColumns(cols, m, k, d) {
		return nil, ErrShape
	}
	p := &Phases{data: make([]uint32, m), mode: mode}
	if mode == Queue6 {
		if !p.packQueue(cols) {
			return nil, ErrShape
		}
		return p, nil
	}
	for i := range m {
		x, mask, ok := foldMask((*[16]byte)(cols[16*i:]))
		if !ok {
			return nil, ErrShape
		}
		p.data[i] = phaseCode(x, mask, mode != Resident6)
	}
	if mode == Plane6 {
		for i := 0; i+32 <= m; i += 32 {
			phaseTranspose((*[32]uint32)(p.data[i:]))
		}
	} else if mode == Five6 {
		for i := 0; i+32 <= m; i += 32 {
			phaseFive((*[32]uint32)(p.data[i:]))
		}
	}
	return p, nil
}

// 32 words become 4 phase bit planes and 28 packed reference words.
// An incomplete last block keeps its inline tags.
func phaseTranspose(block *[32]uint32) {
	var out [32]uint32
	for i, v := range block {
		for j := range 4 {
			out[j] |= (v >> (28 + j) & 1) << i
		}
		at, shift := 4+28*i/32, 28*i%32
		x := v & 0xfffffff
		out[at] |= x << shift
		if shift > 4 {
			out[at+1] |= x >> (32 - shift)
		}
	}
	*block = out
}
