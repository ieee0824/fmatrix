package fmatrix

import (
	"encoding/binary"
	"math"
	"math/bits"
)

// Compact holds panel-ordered, lossless float32 records. It is immutable.
type Compact struct {
	r, c  int
	right bool
	data  []byte
}

// Bytes is the encoded payload including all block headers.
func (p *Compact) Bytes() int { return len(p.data) }

// AppendTo appends the panel stream (dimensions and orientation are external).
func (p *Compact) AppendTo(dst []byte) []byte { return append(dst, p.data...) }

// PackLeft makes an m by k left operand.
func PackLeft(a []float32, m, k int) *Compact { return pack(a, m, k, false, false) }

// PackRight makes a k by n right operand.
func PackRight(b []float32, k, n int) *Compact { return pack(b, k, n, true, false) }
func pack(x []float32, r, c int, right, adaptive bool) *Compact {
	if !shape(x, r, c) {
		panic("fmatrix: invalid compact shape")
	}
	dst := &Compact{r: r, c: c, right: right}
	if len(x) == 0 {
		return dst
	}
	// Measure first to avoid successively larger copies of a large matrix.
	size := visitCompact(nil, x, r, c, right, adaptive, nil)
	dst.data = make([]byte, size)
	visitCompact(dst.data, x, r, c, right, adaptive, nil)
	return dst
}

// AdaptiveRightPanelBytes gives exact byte lengths for successive groups
// of eight columns in PackRightAdaptive. The last group may be short.
// Summing an interval gives the cost of sending those columns as their own
// matrix, without storing an encoded copy of the full right operand.
func AdaptiveRightPanelBytes(b []float32, k, n int) []int {
	if !shape(b, k, n) {
		panic("fmatrix: invalid right shape")
	}
	if n == 0 {
		return nil
	}
	lengths := make([]int, (n-1)/nr+1)
	visitCompact(nil, b, k, n, true, true, lengths)
	return lengths
}

func visitCompact(out []byte, x []float32, r, c int, right, adaptive bool, sizes []int) int {
	outer, inner, step := c, r, mr
	if right {
		outer, inner, step = r, c, nr
	}
	var block [mr * kr]float32
	encode := encodeRecord
	if adaptive {
		encode = adaptiveRecord
	}
	pos := 0
	for p := 0; p < outer; p += kr {
		for i := 0; i < inner; i += step {
			before := pos
			h, w, start := min(inner-i, step), min(outer-p, kr), i*c+p
			if right {
				h, w, start = w, h, p*c+i
			}
			for j := 0; j < h; j++ {
				copy(block[j*w:(j+1)*w], x[start+j*c:])
			}
			for j := 0; j < h*w; j += 64 {
				pos = encode(out, pos, block[j:min(j+64, h*w)])
			}
			if sizes != nil {
				sizes[i/nr] += pos - before
			}
		}
	}
	return pos
}

// Each record stores a sign, local exponent difference and only the
// fraction bits above a common trailing-zero boundary. Special values
// retain their payloads. Width 0 denotes a constant and 32 a raw record.
// Code 33 is used only when signed bytes preserve every bit exactly.
func encodeRecord(out []byte, pos int, x []float32) int {
	a := math.Float32bits(x[0])
	lo, hi, tz := 255, 0, 23
	var diff uint32
	smallInt := true
	for _, v := range x {
		u := math.Float32bits(v)
		diff |= u ^ a
		if smallInt && (!(v >= -128 && v <= 127) || math.Float32bits(float32(int8(v))) != u) {
			smallInt = false
		}
		e := int(u >> 23 & 255)
		lo = min(lo, e)
		hi = max(hi, e)
		tz = min(tz, bits.TrailingZeros32(u))
	}
	width := 24 - tz + bits.Len(uint(hi-lo))
	size := 3 + (len(x)*width+7)/8
	if diff == 0 {
		width = 0
		size = 5
	} else if size >= 1+4*len(x) {
		width = 32
		size = 1 + 4*len(x)
	}
	if smallInt && size > 1+len(x) {
		width = 33
		size = 1 + len(x)
	}
	end := pos + size
	if out == nil {
		return end
	}
	out[pos] = byte(width)
	if width == 0 {
		binary.LittleEndian.PutUint32(out[pos+1:], a)
		return end
	}
	if width == 33 {
		for i, v := range x {
			out[pos+1+i] = byte(int8(v))
		}
		return end
	}
	if width == 32 {
		for i, v := range x {
			binary.LittleEndian.PutUint32(out[pos+1+4*i:], math.Float32bits(v))
		}
		return end
	}
	out[pos+1] = byte(lo)
	out[pos+2] = byte(tz)
	pos += 3
	var buf uint64
	var used uint
	for _, v := range x {
		u := math.Float32bits(v)
		q := ((u&0x7fffffff)-uint32(lo)<<23)>>tz | u>>31<<(width-1)
		buf |= uint64(q) << used
		used += uint(width)
		for used >= 8 {
			out[pos] = byte(buf)
			pos++
			buf >>= 8
			used -= 8
		}
	}
	if used != 0 {
		out[pos] = byte(buf)
	}
	return end
}
func decodePanel(x []float32, in []byte, pos int) int {
	for len(x) > 0 {
		row := x[:min(len(x), 64)]
		x = x[len(row):]
		width := uint(in[pos])
		pos++
		switch width {
		case 0:
			v := math.Float32frombits(binary.LittleEndian.Uint32(in[pos:]))
			pos += 4
			for j := range row {
				row[j] = v
			}
		case 34, 35, 36:
			pos = fixedDecode(row, in, pos, int(width)-33)
		case 33:
			for j := range row {
				row[j] = float32(int8(in[pos]))
				pos++
			}
		case 32:
			for j := range row {
				row[j] = math.Float32frombits(binary.LittleEndian.Uint32(in[pos:]))
				pos += 4
			}
		default:
			base, tz := uint32(in[pos])<<23, uint(in[pos+1])
			pos += 2
			sign := uint32(1) << (width - 1)
			var buf uint64
			var used uint
			for j := range row {
				for used < width {
					buf |= uint64(in[pos]) << used
					pos++
					used += 8
				}
				q := uint32(buf)
				buf >>= width
				used -= width
				u := base + ((q & (sign - 1)) << tz) | ((q & sign) << (32 - width))
				row[j] = math.Float32frombits(u)
			}
		}
	}
	return pos
}

// MulCompact expands just the current pair of panels. The right-hand
// panel is decoded again for the next 16 rows to bound scratch usage.
func (w *Workspace) MulCompact(c []float32, a, b *Compact) {
	if a.right || !b.right || a.c != b.r || !shape(c, a.r, b.c) {
		panic("fmatrix: invalid operands")
	}
	w.multiply(c, nil, nil, a, b, a.r, a.c, b.c)
}

// AppendPi appends the Zero group format, rejecting unsupported encodings.
func (d *Dictionary) AppendPi(dst []byte) ([]byte, bool) {
	if len(d.groups) == 0 || d.offsets != nil {
		return dst, false
	}
	for _, g := range d.groups {
		if len(g.rows)/g.width > 128 {
			return dst, false
		}
	}
	base := 0
	for j, g := range d.groups {
		n := len(g.rows) / g.width
		dst = binary.LittleEndian.AppendUint32(dst, uint32(g.width))
		dst = binary.LittleEndian.AppendUint32(dst, uint32(n))
		for _, x := range g.rows {
			dst = binary.LittleEndian.AppendUint32(dst, math.Float32bits(x))
		}
		for i := 0; i < d.m; i++ {
			id := d.codes[i*len(d.groups)+j]
			dst = binary.LittleEndian.AppendUint32(dst, math.Float32bits(id.factor)|uint32(int(id.index)-base))
		}
		base += n
	}
	return dst, true
}
