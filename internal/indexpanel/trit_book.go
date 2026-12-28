//go:build !armprobe || (bookprobe && tritprobe && code16probe && statesprobe)

package indexpanel

import "encoding/binary"

// TritBookSource chooses how to derive the row stream from the original A.
// Basis and Tile must produce exactly the same retained bytes.
type TritBookSource uint8

const (
	BookBasis TritBookSource = iota
	BookTile
	BookLUT
)

type TritBook struct {
	data              []byte
	m, slots, updates int
	dual              bool
}

func (p *TritBook) Bytes() int        { return len(p.data) }
func (p *TritBook) BackingBytes() int { return cap(p.data) }
func (p *TritBook) WorkLen4() int {
	if p.dual {
		return 4 * p.slots
	}
	return 2 * p.slots
}

// The guest receives physical instructions but never a stream of indices
// to pass straight into an assembly loop. Decode and bound every memory
// access here. Logical IDs allow the same packing code for the two layouts.
func bookCommands(program []byte, slots int, dual, allowSame bool) ([]uint32, bool) {
	if len(program) > 4*4096 || len(program)%4 != 0 || slots < 128 || slots > 512 || dual && slots > 256 {
		return nil, false
	}
	var live [512]bool
	for i := range 128 {
		live[i] = true
	}
	out := make([]uint32, len(program)/4)
	for i := range out {
		v := binary.LittleEndian.Uint32(program[4*i:])
		if v&(1<<18|7<<20) != 0 {
			return nil, false
		}
		x, y, sub, z := v&511, (v>>9)&511, (v>>19)&1, v>>23
		if dual {
			if (x|z|sub)&1 != 0 {
				return nil, false
			}
			x, y, sub, z = x>>1, y>>1, y&1, z>>1
		}
		if int(z) >= slots || !live[x] || !live[y] || x == y && !allowSame {
			return nil, false
		}
		out[i] = x | y<<9 | sub<<19 | z<<23
		live[z] = true
	}
	return out, true
}

// PackTritBook retains one word per update, plus the derived row stream.
// Neither the source matrix, the scratch commands nor the plan metadata
// are needed on subsequent products.
func PackTritBook(a []int8, m, k int, source TritBookSource, dual bool, slots, size int, program, hints []byte) (*TritBook, error) {
	if m < 1 || m > 4096 || k != 128 || len(a) != m*128 || source > BookLUT || len(hints) > 65536 ||
		source != BookLUT && len(hints) != 0 || len(program) > 16384 || size < len(program)+m || size > len(program)+258*m {
		return nil, ErrShape
	}
	commands, ok := bookCommands(program, slots, dual, source == BookLUT)
	if !ok {
		return nil, ErrShape
	}
	for _, v := range a {
		if uint8(v+1) > 2 {
			return nil, ErrShape
		}
	}
	p := &TritBook{data: make([]byte, size), m: m, slots: slots, updates: len(commands), dual: dual}
	copy(p.data, program)
	body := p.data[len(program):]
	switch source {
	case BookBasis:
		ok = tritBookBasis(body, a, m, slots, dual, commands)
	case BookTile:
		ok = tritBookTile(body, a, m, slots, dual, commands)
	case BookLUT:
		ok = tritBookLUT(body, a, m, slots, dual, commands, hints)
	}
	if !ok {
		return nil, ErrShape
	}
	return p, nil
}

func (p *TritBook) Mul4(dst []int32, b []int8, w []uint32) error {
	if p == nil || p.m < 1 || len(dst) != 4*p.m || len(b) != 512 || len(w) < p.WorkLen4() {
		return ErrShape
	}
	if !p.nativeBook(dst, b, w) {
		p.goBook(dst, b, w)
	}
	return nil
}

func (p *TritBook) goBook(dst []int32, b []int8, w []uint32) {
	for j := range 128 {
		v := codeInput(b, j, false)
		if p.dual {
			putRoundEntry(w, 2*j, v)
			putRoundEntry(w, 2*j+1, tritMinus(v))
		} else {
			putRoundEntry(w, j, v)
		}
	}
	for i := range p.updates {
		op := binary.LittleEndian.Uint32(p.data[4*i:])
		a := roundEntry(w, int(op&511))
		bv := roundEntry(w, int((op>>9)&511))
		if op&(1<<19) != 0 {
			bv = tritMinus(bv)
		}
		v := roundAdd(a, bv, false)
		z := int(op >> 23)
		putRoundEntry(w, z, v)
		if p.dual {
			putRoundEntry(w, z+1, tritMinus(v))
		}
	}
	lo, hi := 4*p.updates, len(p.data)
	parts := 2
	if p.dual {
		parts = 1
	}
	for i := range p.m {
		var sum uint64
		for j := range parts {
			hi--
			for range 128 - int(p.data[hi]) {
				v := roundEntry(w, int(binary.LittleEndian.Uint16(p.data[lo:]))>>3)
				if j == 1 {
					v = tritMinus(v)
				}
				sum = roundAdd(sum, v, false)
				lo += 2
			}
		}
		projectStore(dst[4*i:], sum)
	}
	if lo != hi {
		panic("ternary dictionary stream")
	}
}
