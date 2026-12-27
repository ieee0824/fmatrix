//go:build !armprobe || code16probe

package indexpanel

import (
	"encoding/binary"
	"math"
)

// CodeMode chooses the executable form of a binary support of size <=5.
// The fixed 40-triple family has exactly 65536 different supports.
type CodeMode byte

const (
	CodeFlat     CodeMode = iota // five bytes, with B[128] = 0
	CodeWide                     // the same five bytes, widened right
	Code16Go                     // exact two-byte inverse, Go scan
	Code16                       // exact two-byte inverse, native scan
	Code16Linear                 // packed polynomial in general-purpose registers
	Code16Near                   // only neighboring codes need special handling
	Code16Side                   // plain ordered pairs, fix X (or the single Z) separately
	Code17                       // encode X by operand order, append one bit per row for Z
	Code18                       // explicit two-bit bias
	Code24                       // one byte per operand and one byte of bias
)

// CodePlan uses an implicit, common partial-sum table. Its left payload
// comprises one mode byte followed by the row stream and the two counts
// of corrections and overwritten rows (unless the plan is direct).
type CodePlan struct {
	m    int
	data []byte
}

func (p *CodePlan) Mode() CodeMode { return CodeMode(p.data[0]) }
func (p *CodePlan) Bytes() int     { return len(p.data) }
func (p *CodePlan) WorkLen4() int {
	switch p.Mode() {
	case CodeFlat:
		return 129
	case CodeWide:
		return 2 * 129
	default:
		return 2 * 260
	}
}
func (p *CodePlan) Patches() (int, int) {
	if p.Mode() <= CodeWide {
		return 0, 0
	}
	return int(binary.LittleEndian.Uint32(p.data[1:])), int(binary.LittleEndian.Uint32(p.data[5:]))
}
func codePayload(mode CodeMode, m int) int {
	switch mode {
	case CodeFlat, CodeWide:
		return 5 * m
	case Code17:
		return 2*m + (m+7)/8
	case Code18:
		return 2*m + (m+3)/4
	case Code24:
		return 3 * m
	default:
		return 2 * m
	}
}

// PackCode16 starts from dense binary input. Unknown supports never
// change the answer. Above the specified threshold use CodeWide for all
// rows. Negative maxima and rows of weight >5 are invalid for this API.
func PackCode16(a []int8, m, k int, mode CodeMode, maxPatches int) (*CodePlan, error) {
	if k != 128 || m < 1 || m > len(a)/128 || m*128 != len(a) || uint64(m) > math.MaxInt32 ||
		mode > Code24 || maxPatches < 0 {
		return nil, ErrShape
	}
	flat := make([]byte, 1+5*m)
	for i := range m {
		pos := 1 + 5*i
		stop := pos + 5
		for j, x := range a[i*128 : (i+1)*128] {
			if x == 0 {
				continue
			}
			if x != 1 || pos >= stop {
				return nil, ErrShape
			}
			flat[pos] = byte(j)
			pos++
		}
		for pos < stop {
			flat[pos] = 128
			pos++
		}
	}
	if mode <= CodeWide {
		flat[0] = byte(mode)
		return &CodePlan{m, flat}, nil
	}
	raw := make([]byte, 9+codePayload(mode, m))
	raw[0] = byte(mode)
	buf := raw[9:]
	var side, fix []byte
	for i := range m {
		row := codeRow(flat[1+5*i : 6+5*i])
		v, ok := codeEncode(row)
		if !ok {
			if len(fix)/9 >= maxPatches {
				flat[0] = byte(CodeWide)
				return &CodePlan{m, flat}, nil
			}
			fix = binary.LittleEndian.AppendUint32(fix, uint32(i))
			fix = append(fix, row[:]...)
			// The product overwrites this row after the regular pass.
			continue
		}
		if mode <= Code16Linear {
			binary.LittleEndian.PutUint16(buf[2*i:], v)
			continue
		}
		x, y, bias := codeDecode(v)
		switch mode {
		case Code16Near:
			x, y = codeNearEncode(x, y, bias)
		case Code16Side:
			x, y = min(x, y), max(x, y)
			if bias&1 != 0 {
				x, y = y, x
			}
			if bias&2 != 0 || x == y && bias&1 != 0 {
				// X corrections always have two distinct operands.
				flag := uint32(0)
				if x == y {
					flag = 1
				}
				side = binary.LittleEndian.AppendUint32(side, uint32(i)<<1|flag)
			}
		case Code17:
			x, y = min(x, y), max(x, y)
			if bias&2 != 0 {
				x, y = y, x
			}
			buf[2*m+i/8] |= byte(bias&1) << (i % 8)
		case Code18:
			buf[2*m+i/4] |= byte(bias) << (2 * (i % 4))
		case Code24:
			buf[2*m+i] = byte(bias)
		}
		buf[2*i], buf[2*i+1] = byte(x), byte(y)
	}
	binary.LittleEndian.PutUint32(raw[1:], uint32(len(side)/4))
	binary.LittleEndian.PutUint32(raw[5:], uint32(len(fix)/9))
	data := make([]byte, len(raw)+len(side)+len(fix))
	copy(data, raw)
	copy(data[len(raw):], side)
	copy(data[len(raw)+len(side):], fix)
	return &CodePlan{m, data}, nil
}

const codeSign = uint64(0x8000800080008000)

func codeInput(b []int8, j int, linear bool) uint64 {
	if j == 128 {
		return 0
	}
	x := b[4*j : 4*j+4]
	t := quad{int64(x[0]), int64(x[1]), int64(x[2]), int64(x[3])}
	if linear {
		return uint64(t.linear())
	}
	return t.lanes()
}

func codeBuildGo(w []uint32, b []int8, linear bool) {
	for t := 0; t < 42; t++ {
		start, pos := 6+3*t, 6*t
		if t >= 40 {
			start, pos = 3*(t-40), 240+7*(t-40)
		}
		x, y, z := codeInput(b, start, linear), codeInput(b, start+1, linear), codeInput(b, start+2, linear)
		putRoundEntry(w, pos, x)
		putRoundEntry(w, pos+1, y)
		putRoundEntry(w, pos+2, z)
		putRoundEntry(w, pos+3, roundAdd(y, z, linear))
		putRoundEntry(w, pos+4, roundAdd(x, z, linear))
		putRoundEntry(w, pos+5, roundAdd(x, y, linear))
	}
	codeFinish(w, b, linear)
}

func codeFinish(w []uint32, b []int8, linear bool) {
	v := codeInput(b, 126, linear)
	putRoundEntry(w, 246, 0)
	putRoundEntry(w, 253, v)
	putRoundEntry(w, 254, roundAdd(roundEntry(w, 240), v, linear))
	putRoundEntry(w, 255, roundAdd(roundEntry(w, 247), v, linear))
	c := uint64(0)
	if linear {
		c = codeSign
	}
	x, z := roundEntry(w, 241), codeInput(b, 127, linear)
	putRoundEntry(w, 256, c)
	putRoundEntry(w, 257, c+z)
	putRoundEntry(w, 258, c+x)
	putRoundEntry(w, 259, c+roundAdd(x, z, linear))
}

func codeScanGo(dst []int32, w []uint32, rows []byte, mode CodeMode, start int) {
	m := len(dst) / 4
	for i := start; i < m; i++ {
		a, b, d := int(rows[2*i]), int(rows[2*i+1]), 0
		switch mode {
		case Code16Near:
			a, b, d = codeNearDecode(a, b)
		case Code16Side:
			if a > b {
				d = 1
			}
		case Code17:
			d = int(rows[2*m+i/8]>>(i%8)) & 1
			if a > b {
				d += 2
			}
		case Code18:
			d = int(rows[2*m+i/4]>>(2*(i%4))) & 3
		case Code24:
			d = int(rows[2*m+i])
		default:
			a, b, d = codeDecode(uint16(a) | uint16(b)<<8)
		}
		x, y, z := roundEntry(w, a), roundEntry(w, b), roundEntry(w, 256+d)
		if mode == Code16Linear {
			projectStore(dst[i*4:], (x+y+z)^codeSign)
		} else {
			projectStore(dst[i*4:], roundAdd(roundAdd(x, y, false), z, false))
		}
	}
}

func codeFive(out []int32, b []int8, cols []byte, w []uint32) {
	v := uint64(0)
	for _, j := range cols {
		if w != nil {
			v = roundAdd(v, roundEntry(w, int(j)), false)
		} else {
			v = roundAdd(v, codeInput(b, int(j), false), false)
		}
	}
	projectStore(out, v)
}

func (p *CodePlan) Mul4(dst []int32, b []int8, w []uint32) error {
	if p == nil || p.m < 1 || len(dst) != 4*p.m || len(b) != 512 || len(w) < p.WorkLen4() {
		return ErrShape
	}
	mode, m := p.Mode(), p.m
	if mode <= CodeWide {
		rows := p.data[1:]
		if codeDirectNative(dst, b, w, rows, mode) {
			return nil
		}
		if mode == CodeWide {
			for j := range 129 {
				putRoundEntry(w, j, codeInput(b, j, false))
			}
		} else {
			w = nil
		}
		for i := range m {
			codeFive(dst[4*i:], b, rows[5*i:5*i+5], w)
		}
		return nil
	}
	count, bad := p.Patches()
	fix := len(p.data) - 9*bad
	first := fix - 4*count
	rows := p.data[9:first]
	if mode == Code16Go || !codeBuildNative(w, b, mode) {
		codeBuildGo(w, b, mode == Code16Linear)
		if mode == Code16Near {
			codeReorderGo(w)
		}
	}
	start := 0
	if mode != Code16Go {
		start = codeScanNative(dst, w, rows, mode)
	}
	if start < m {
		codeScanGo(dst, w, rows, mode, start)
	}
	for j := first; j < fix; j += 4 {
		d := binary.LittleEndian.Uint32(p.data[j:])
		at := int(d>>1) * 4
		col := 1 + 126*int(d&1)
		for k := range 4 {
			dst[at+k] += int32(b[4*col+k])
		}
	}
	for j := fix; j < len(p.data); j += 9 {
		i := int(binary.LittleEndian.Uint32(p.data[j:]))
		codeFive(dst[4*i:], b, p.data[j+4:j+9], nil)
	}
	return nil
}
