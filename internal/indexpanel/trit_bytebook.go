//go:build !armprobe || (bytebookprobe && bookprobe && tritprobe && code16probe && statesprobe)

package indexpanel

import (
	"encoding/binary"
	"math/bits"
)

// TritByteBook keeps the validated physical program followed by one byte
// per residual term. A bank contains at most 256 physical right-table slots.
type TritByteBook struct {
	data              []byte
	m, slots, updates int
	dual, wide        bool
}

func (p *TritByteBook) Bytes() int        { return len(p.data) }
func (p *TritByteBook) BackingBytes() int { return cap(p.data) }
func (p *TritByteBook) WorkLen4() int {
	if p.dual {
		return 4 * p.slots
	}
	return 2 * p.slots
}

func (p *TritByteBook) lists() int {
	n := 1
	if !p.dual {
		n *= 2
	}
	if p.wide {
		n *= 2
	}
	return n
}

// PackTritByteBook takes the same program and original *two-byte* size as
// PackTritBook with BookTile. It packs directly from a and never materializes
// the original array of halfword offsets. No row hints are accepted.
func PackTritByteBook(a []int8, m, k int, dual bool, slots, size int, program []byte) (*TritByteBook, error) {
	if m < 1 || m > 4096 || k != 128 || len(a) != m*128 || len(program) > 16384 {
		return nil, ErrShape
	}
	headers := 2 * m
	if dual {
		headers = m
	}
	if size < len(program)+headers || size > len(program)+headers+256*m {
		return nil, ErrShape
	}
	body := size - len(program) - headers
	if body&1 != 0 {
		return nil, ErrShape
	}
	commands, ok := bookCommands(program, slots, dual, false)
	if !ok {
		return nil, ErrShape
	}
	for _, v := range a {
		if uint8(v+1) > 2 {
			return nil, ErrShape
		}
	}
	p := &TritByteBook{m: m, slots: slots, updates: len(commands), dual: dual,
		wide: slots > 256 || dual && slots > 128}
	p.data = make([]byte, len(program)+body/2+p.lists()*m)
	copy(p.data, program)
	dst := p.data[len(program):]
	if !p.packBytes(dst, a, commands) {
		return nil, ErrShape
	}
	return p, nil
}

// Full words grow from the start, headers and 0..3 trailing bytes from
// the end. Short lists use h=-1-t and are read entirely from the high
// end. Otherwise h=131-t, so h>>2 skips 32-floor(t/4) whole words and
// h&3 skips 3-(t%4) tail positions.
type byteBookCursor struct {
	next, stop, tail int
}

// A set bit below bit 16 denotes a positive term. A dual table uses the
// sign in the physical ID. The plain table visits negative banks first
// (0,1), negates once, then visits positive banks in reverse (1,0).
func (p *TritByteBook) byteSlot(j, sign int) (list int, id byte) {
	if p.dual {
		return j >> 7, byte(2*j + sign)
	}
	bank := j >> 8
	if sign != 0 {
		return bank, byte(j)
	}
	if p.wide {
		return 3 - bank, byte(j)
	}
	return 1, byte(j)
}

func (p *TritByteBook) packBytes(dst []byte, a []int8, commands []uint32) bool {
	lists, lo, hi := p.lists(), 0, len(dst)
	var mask [512]uint32
	for start := 0; start < p.m; start += 16 {
		n := min(16, p.m-start)
		tritBookTranspose(&mask, a[128*start:], n)
		clear(mask[128:p.slots])
		if !tritBookApply(&mask, commands) {
			return false
		}
		var at [16][4]byteBookCursor
		for j, word := range mask[:p.slots] {
			for word != 0 {
				bit := bits.TrailingZeros32(word)
				list, _ := p.byteSlot(j, bit>>4)
				at[bit&15][list].stop++
				word &= word - 1
			}
		}
		for row := range n {
			for list := range lists {
				c := &at[row][list]
				t := c.stop
				if t > 128 || hi-lo < t+1 {
					return false
				}
				hi--
				whole := t &^ 3
				if t < 8 {
					whole = 0
					dst[hi] = ^byte(t)
				} else {
					dst[hi] = byte(131 - t)
				}
				c.next, c.stop, c.tail = lo, lo+whole, hi-1
				lo = c.stop
				hi -= t - whole
			}
		}
		for j, word := range mask[:p.slots] {
			for word != 0 {
				bit := bits.TrailingZeros32(word)
				list, id := p.byteSlot(j, bit>>4)
				c := &at[bit&15][list]
				if c.next < c.stop {
					dst[c.next] = id
					c.next++
				} else {
					dst[c.tail] = id
					c.tail--
				}
				word &= word - 1
			}
		}
	}
	return lo == hi
}

func (p *TritByteBook) Mul4(dst []int32, b []int8, w []uint32) error {
	if p == nil || p.m < 1 || len(dst) != 4*p.m || len(b) != 512 || len(w) < p.WorkLen4() {
		return ErrShape
	}
	if !p.nativeByteBook(dst, b, w) {
		p.goByteBook(dst, b, w)
	}
	return nil
}

func (p *TritByteBook) goByteBook(dst []int32, b []int8, w []uint32) {
	for j := range 128 {
		v := codeInput(b, j, false)
		if p.dual {
			putRoundEntry(w, 2*j, v)
			putRoundEntry(w, 2*j+1, tritMinus(v))
		} else {
			putRoundEntry(w, j, v)
		}
	}
	for j := range p.updates {
		op := binary.LittleEndian.Uint32(p.data[4*j:])
		x := roundEntry(w, int(op&511))
		y := roundEntry(w, int(op>>9&511))
		if op&(1<<19) != 0 {
			y = tritMinus(y)
		}
		v, z := roundAdd(x, y, false), int(op>>23)
		putRoundEntry(w, z, v)
		if p.dual {
			putRoundEntry(w, z+1, tritMinus(v))
		}
	}
	lo, hi, lists := 4*p.updates, len(p.data), p.lists()
	for row := range p.m {
		var sum uint64
		for list := range lists {
			if !p.dual && list == lists/2 {
				sum = tritMinus(sum)
			}
			base := 0
			if p.wide && (list == 1 || list == 2) {
				base = 256
			}
			hi--
			h := p.data[hi]
			whole, tail := 0, int(^h)
			if h < 128 {
				t := 131 - int(h)
				whole, tail = t&^3, t&3
			}
			for _, id := range p.data[lo : lo+whole] {
				sum = roundAdd(sum, roundEntry(w, base+int(id)), false)
			}
			lo += whole
			for range tail {
				hi--
				sum = roundAdd(sum, roundEntry(w, base+int(p.data[hi])), false)
			}
		}
		projectStore(dst[4*row:], sum)
	}
	if lo != hi {
		panic("ternary byte stream")
	}
}
