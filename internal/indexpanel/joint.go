//go:build !armprobe || jointprobe

package indexpanel

import "encoding/binary"

// Joint holds one dictionary shared by the two halves of each row,
// or a matched control with distinct dictionaries. The serialized header
// carries width and both extents. The host and guest must only execute
// plans they have constructed and verified.
type Joint struct {
	m, k int
	data []byte
}

func (p *Joint) Bytes() int { return len(p.data) }
func (p *Joint) WorkLen4() int {
	n := int(p.data[2]) + 1
	if p.data[0]&128 != 0 {
		n += int(p.data[3]) + 1
	}
	return 2 * n
}
func (p *Joint) Patches() int { return int(binary.LittleEndian.Uint32(p.data[4:8])) }

// One program record builds n entries. Either read h columns each or
// add all w members of this component and subtract the w-h holes.
func jointBuildGo(work []uint32, b []int8, prog []byte, h int) {
	pos := 0
	for len(prog) > 0 {
		n, w := int(prog[0])+1, int(prog[1])
		prog = prog[2:]
		var common uint64
		for _, col := range prog[:w] {
			common = roundAdd(common, stateSign(b, col), false)
		}
		prog = prog[w:]
		step := h
		if w != 0 {
			step = w - h
		}
		for range n {
			acc := common
			for _, col := range prog[:step] {
				if w != 0 {
					col |= 128
				}
				acc = roundAdd(acc, stateSign(b, col), false)
			}
			putRoundEntry(work, pos, acc)
			pos++
			prog = prog[step:]
		}
	}
}

func jointScanGo(dst []int32, w []uint32, rows []byte, width, offset, start int) {
	q := (width + 1) / 2
	mask := int(1<<q) - 1
	for i := start; i < len(dst)/4; i++ {
		a, c := 0, 0
		if width == 16 {
			a, c = int(rows[2*i]), int(rows[2*i+1])+offset
		} else {
			v := int(stateWord(rows, i*width, width)) & ((1 << width) - 1)
			a = v & mask
			c = (a + (v >> q) + 1) & mask
		}
		projectStore(dst[4*i:], roundAdd(roundEntry(w, a), roundEntry(w, c), false))
	}
}

func (p *Joint) Mul4(dst []int32, b []int8, work []uint32) error {
	if p == nil || p.m < 1 || len(dst) != 4*p.m || len(b) != 4*p.k || len(work) < p.WorkLen4() {
		return ErrShape
	}
	h, width := int(p.data[0]&31), int(p.data[1])
	offset := 0
	if p.data[0]&128 != 0 {
		offset = int(p.data[2]) + 1
	}
	scalar := p.data[0]&64 != 0
	end := len(p.data) - (4+2*h)*p.Patches()
	first := end - (p.m*width+7)/8
	prog, rows, patches := p.data[8:first], p.data[first:end], p.data[end:]
	if scalar || !jointBuildNative(work, b, prog, h) {
		jointBuildGo(work, b, prog, h)
	}
	start := 0
	if !scalar {
		start = jointScanNative(dst, work, rows, width, offset)
	}
	if start < p.m {
		jointScanGo(dst, work, rows, width, offset, start)
	}
	for len(patches) != 0 {
		i := int(binary.LittleEndian.Uint32(patches))
		cols := patches[4 : 4+2*h]
		if h == 8 && !scalar && quotaNative(b, nil) {
			unrolled16(&dst[4*i], &b[0], &cols[0], 1)
		} else {
			var acc uint64
			for _, col := range cols {
				acc = roundAdd(acc, stateSign(b, col), false)
			}
			projectStore(dst[4*i:], acc)
		}
		patches = patches[4+2*h:]
	}
	return nil
}
