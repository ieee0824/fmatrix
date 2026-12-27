//go:build !armprobe || statesprobe

package indexpanel

import (
	"encoding/binary"
	"math/bits"
)

func (p *StateTables) Bytes() int    { return len(p.data) }
func (p *StateTables) WorkLen4() int { return p.entries * 2 }

// stateSign folds a column into the common bias with flip=1. The
// opposite correction then subtracts it. Widen before negating -128.
func stateSign(b []int8, col byte) uint64 {
	src := (*[4]int8)(b[4*int(col&127):])
	sign := int64(1) - 2*int64(col>>7)
	return quad{sign * int64(src[0]), sign * int64(src[1]), sign * int64(src[2]), sign * int64(src[3])}.lanes()
}

func stateBias(b []int8, cols []byte) uint64 {
	var bias uint64
	for _, col := range cols {
		if col >= 128 {
			bias = roundAdd(bias, stateSign(b, col&127), false)
		}
	}
	return bias
}

// Decode the two disjoint exception masks for one column. The split
// population determines how much space to make before the backward pass.
type stateMap [4]uint64

func (v *stateMap) contains(i int) bool { return v[i>>6]>>(i&63)&1 != 0 }
func (v *stateMap) load(src []byte) int {
	n := 0
	for i, x := range src {
		v[i/8] |= uint64(x) << (8 * (i % 8))
		n += bits.OnesCount8(x)
	}
	return n
}
func (v *stateMap) periodic(p, step int) int {
	for i := 0; i < p; i += step {
		v[i>>6] |= 1 << (i & 63)
	}
	return (p + step - 1) / step
}

func stateMaps(src []byte, p int, split, extra *stateMap) (used, adds int) {
	*split, *extra = stateMap{}, stateMap{}
	op, n := int(src[0]), (p+7)/8
	used = 1
	switch {
	case op == 0:
		*split = stateMap{^uint64(0), ^uint64(0), ^uint64(0), ^uint64(0)}
		adds = p
	case op == 1:
	case op <= 4:
		if op != 3 {
			adds = split.load(src[used : used+n])
			used += n
		}
		if op != 2 {
			extra.load(src[used : used+n])
			used += n
		}
	case op <= 127:
		adds = split.periodic(p, op-4)
	default:
		extra.periodic(p, op-127)
	}
	return
}

// During a backward pass, no child overwrites an unread parent.
func stateExpand(w []uint32, b []int8, cols, prog []byte) int {
	putRoundEntry(w, 0, stateBias(b, cols))
	pos, p := 0, 1
	for _, col := range cols {
		if prog[pos] == 1 {
			pos++
			continue
		}
		var split, extra stateMap
		used, ns := stateMaps(prog[pos:], p, &split, &extra)
		pos += used
		delta := stateSign(b, col)
		dst := p + ns
		for i := p - 1; i >= 0; i-- {
			x := roundEntry(w, i)
			if split.contains(i) {
				y := roundAdd(x, delta, false)
				if col >= 128 {
					x, y = y, x
				}
				dst--
				putRoundEntry(w, dst, y)
			} else if extra.contains(i) {
				x = roundAdd(x, delta, false)
			}
			dst--
			putRoundEntry(w, dst, x)
		}
		p += ns
	}
	return pos
}

// Append only the changed child. A split and an in-place correction
// cannot target the same parent, so neither loop has a read-after-write
// dependency within one column.
func stateAppendGo(w []uint32, b []int8, cols, prog []byte) int {
	return stateAppendSeededGo(w, b, cols, prog, stateBias(b, cols))
}

func stateAppendSeededGo(w []uint32, b []int8, cols, prog []byte, seed uint64) int {
	putRoundEntry(w, 0, seed)
	pos, p := 0, 1
	for _, col := range cols {
		ns, ne := int(prog[pos]), int(prog[pos+1])
		pos += 2
		delta := stateSign(b, col)
		for _, id := range prog[pos : pos+ns] {
			putRoundEntry(w, p, roundAdd(roundEntry(w, int(id)), delta, false))
			p++
		}
		pos += ns
		for _, id := range prog[pos : pos+ne] {
			putRoundEntry(w, int(id), roundAdd(roundEntry(w, int(id)), delta, false))
		}
		pos += ne
	}
	return pos
}

type stateLayout struct {
	base            [8]int
	width           [8]int
	mask            [8]uint64
	fields, rowBits int
}

func (p *StateTables) build(w []uint32, b []int8, d *stateLayout) []byte {
	src := p.data[1:]
	d.fields = int(p.data[0])
	base := 0
	for i := range d.fields {
		n := int(src[0])
		count := int(binary.LittleEndian.Uint16(src[1:])) + 1
		cols := src[3 : 3+n]
		src = src[3+n:]
		d.base[i] = base
		d.width[i] = bits.Len(uint(count - 1))
		if p.byteRows {
			d.width[i] = 8
		}
		d.mask[i] = 1<<d.width[i] - 1
		d.rowBits += d.width[i]
		work := w[2*base : 2*(base+count)]
		var used int
		if p.sparse {
			used = stateAppendNative(work, b, cols, src)
		} else {
			used = stateExpand(work, b, cols, src)
		}
		src = src[used:]
		base += count
	}
	return src
}

// The row stream has no alignment padding or guard byte. Up to 64 bits
// can straddle nine bytes at nonzero offsets.
func stateWord(src []byte, bit, width int) uint64 {
	src = src[bit/8:]
	s := bit % 8
	if len(src) >= 8 {
		v := binary.LittleEndian.Uint64(src) >> s
		if width+s > 64 {
			v |= uint64(src[8]) << (64 - s)
		}
		return v
	}
	var v uint64
	for i, x := range src {
		v |= uint64(x) << (8 * i)
	}
	return v >> s
}

func stateRowsGo(dst []int32, w []uint32, rows []byte, d *stateLayout, first int) {
	for i := first; i < len(dst)/4; i++ {
		x := stateWord(rows, i*d.rowBits, d.rowBits)
		value := roundEntry(w, int(x&d.mask[0]))
		for j := 1; j < d.fields; j++ {
			x >>= d.width[j-1]
			value = roundAdd(value, roundEntry(w, d.base[j]+int(x&d.mask[j])), false)
		}
		projectStore(dst[4*i:], value)
	}
}

func (p *StateTables) Mul4(dst []int32, b []int8, w []uint32) error {
	if p == nil || p.m <= 0 || len(dst) != 4*p.m || len(b) != 4*p.k || len(w) < p.WorkLen4() {
		return ErrShape
	}
	var d stateLayout
	rows := p.build(w, b, &d)
	first := stateRowsNative(dst, w, rows, &d)
	if 4*first < len(dst) {
		stateRowsGo(dst, w, rows, &d, first)
	}
	return nil
}
