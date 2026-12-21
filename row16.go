package fmatrix

import (
	"encoding/binary"
	"math"
	"slices"
)

// Row16 is an immutable dictionary in exactly the byte layout consumed
// by the Zero. Each row reference stores a sign, an 8-bit biased exponent,
// and an index into a batch of at most 128 representatives.
type Row16 struct {
	m, k int
	data []byte
}

// Bytes counts the complete left payload including batch metadata and padding.
func (a *Row16) Bytes() int { return len(a.data) }

// AppendTo appends the left payload for the Pi's row16 mode.
func (a *Row16) AppendTo(dst []byte) []byte { return append(dst, a.data...) }

// PackRow16 makes a standalone compressed matrix. The original dictionary
// is no longer needed. Raw matrices, patch streams and groups with more
// than 128 representatives are not representable by this format.
func (d *Dictionary) PackRow16() (*Row16, bool) {
	b, ok := d.appendRows(nil)
	if !ok {
		return nil, false
	}
	return &Row16{d.m, d.k, b}, true
}

// A maximal batch fixes both the table addresses and the consumption order
// of a compressed B. A batch never splits a group.
func (d *Dictionary) batchEnd(first int) (last, rows, depth int) {
	last = first
	for last < len(d.groups) && last < first+16 {
		g := d.groups[last]
		r := len(g.rows) / g.width
		if rows+r > 128 {
			break
		}
		rows += r
		depth += g.width
		last++
	}
	return
}

func (d *Dictionary) appendRows(dst []byte) ([]byte, bool) {
	return d.appendRowsFormat(dst, false)
}

// Byte codes use a group-local row index. The dense coefficients still
// take exactly r*d values, even for groups with fewer than eight rows.
func (d *Dictionary) appendRowsFormat(dst []byte, narrow bool) ([]byte, bool) {
	if len(d.groups) == 0 || d.offsets != nil || d.m > 8192 || d.k > 8192 {
		return dst, false
	}
	size, step := 0, 2
	if narrow {
		step = 1
	}
	for first := 0; first < len(d.groups); {
		last, _, _ := d.batchEnd(first)
		if last == first {
			return dst, false
		}
		size += 4 + (step*d.m*(last-first)+3)&^3
		for _, g := range d.groups[first:last] {
			if narrow && len(g.rows)/g.width > 8 {
				return dst, false
			}
			size += 4 + 4*len(g.rows)
		}
		first = last
	}
	out := slices.Grow(dst, size)
	le := binary.LittleEndian
	for first, base := 0, 0; first < len(d.groups); {
		last, rows, _ := d.batchEnd(first)
		out = le.AppendUint32(out, uint32(last-first))
		var origins [16]int
		at := base
		for j, g := range d.groups[first:last] {
			origins[j] = at
			at += len(g.rows) / g.width
			out = le.AppendUint32(out, uint32(g.width)|uint32(len(g.rows)/g.width)<<16)
			for _, x := range g.rows {
				out = le.AppendUint32(out, math.Float32bits(x))
			}
		}
		for i := range d.m {
			pos := i * len(d.groups)
			for j, c := range d.codes[pos+first : pos+last] {
				u := math.Float32bits(c.factor)
				id := int(c.index) - base
				if u&0x7fffff != 0 || (u>>23)&255 == 0 || (u>>23)&255 == 255 || id < 0 || id >= rows {
					return dst, false
				}
				if narrow {
					local := int(c.index) - origins[j]
					v, ok := byteCode(local, c.factor)
					if !ok || local >= len(d.groups[first+j].rows)/d.groups[first+j].width {
						return dst, false
					}
					out = append(out, v)
				} else {
					out = le.AppendUint16(out, uint16(u>>16)|uint16(id))
				}
			}
		}
		for range (-step * d.m * (last - first)) & 3 {
			out = append(out, 0)
		}
		base += rows
		first = last
	}
	return out, true
}

// AppendPiRow16 writes a fused dictionary with 16-bit references for app v18+.
func (d *Dictionary) AppendPiRow16(dst []byte) ([]byte, bool) { return d.appendRows(dst) }

// AppendPiRow16Combined also compresses B, in the same order as AppendPiCombined.
func (d *Dictionary) AppendPiRow16Combined(dst []byte, b []float32, n int) ([]byte, int, bool) {
	return d.appendCombined(dst, b, n, true)
}

type rowGroup struct {
	width, count, base int
	values             []byte
}
type rowBatch struct {
	num, depth, total int
	groups            [16]rowGroup
	refs              []byte
}

// Only streams built by appendRows can back a Row16. External data is
// instead validated by the Zero before reaching its inner loop.
func (t *rowBatch) read(src []byte, m int) []byte {
	return t.readFormat(src, m, false)
}

func (t *rowBatch) readFormat(src []byte, m int, narrow bool) []byte {
	le := binary.LittleEndian
	t.num, t.depth, t.total = int(le.Uint32(src)), 0, 0
	src = src[4:]
	for j := range t.num {
		tag := le.Uint32(src)
		d, r := int(tag&65535), int(tag>>16)
		end := 4 + 4*d*r
		t.groups[j] = rowGroup{d, r, t.total, src[4:end]}
		t.depth += d
		t.total += r
		src = src[end:]
	}
	size := m * t.num * 2
	if narrow {
		size = m * t.num
		// Keep each group at a constant stride in the scratch table.
		for j := range t.num {
			t.groups[j].base = j * 8
		}
		t.total = 8 * t.num
	}
	t.refs = src[:size]
	return src[(size+3)&^3:]
}
func rowCode(b []byte) (int, float32) {
	h := binary.LittleEndian.Uint16(b)
	return int(h & 127), math.Float32frombits(uint32(h&0xff80) << 16)
}

// Unpack reconstructs all the original FP32 input bits into dst.
func (a *Row16) Unpack(dst []float32) {
	a.unpack(dst, false)
}

func (a *Row16) unpack(dst []float32, narrow bool) {
	if !shape(dst, a.m, a.k) {
		panic("fmatrix: invalid Row16 destination")
	}
	a.unpackRows(dst, narrow, 0, a.m)
}

func (a *Row16) unpackRows(dst []float32, narrow bool, first, count int) {
	var batch rowBatch
	for rest, start := a.data, 0; len(rest) > 0; {
		rest = batch.readFormat(rest, a.m, narrow)
		for i := range count {
			p := i*a.k + start
			for j, g := range batch.groups[:batch.num] {
				var id int
				var scale float32
				pos := (first+i)*batch.num + j
				if narrow {
					id, scale = localCode(batch.refs[pos])
				} else {
					id, scale = rowCode(batch.refs[2*pos:])
					id -= g.base
				}
				s := g.values[4*id*g.width:]
				for z := range g.width {
					x := math.Float32frombits(binary.LittleEndian.Uint32(s[4*z:]))
					if scale != 1 {
						x *= scale
					}
					dst[p+z] = x
				}
				p += g.width
			}
		}
		start += batch.depth
	}
}

// MulRow16 computes C=AB from the compressed bytes without unpacking A.
// Use separate workspaces and outputs for concurrent products.
func (w *DictionaryWorkspace) MulRow16(c []float32, a *Row16, b []float32, n int) {
	if !shape(c, a.m, n) || !shape(b, a.k, n) {
		panic("fmatrix: invalid Row16 product")
	}
	w.mulRows(c, a, b, n, nil, nil, false)
}

func (w *DictionaryWorkspace) mulRows(c []float32, a *Row16, b []float32, n int, packed, corrections []byte, narrow bool) {
	clear(c)
	var batch rowBatch
	for rest, start := a.data, 0; len(rest) > 0; {
		rest = batch.readFormat(rest, a.m, narrow)
		next := corrections
		for j := 0; j < n; j += nr {
			next = corrections
			width := min(nr, n-j)
			table := w.table[:batch.total*width]
			clear(table)
			k := start
			for _, g := range batch.groups[:batch.num] {
				for p := 0; p < g.width; p += kr {
					d := min(kr, g.width-p)
					right := w.panels.right[:d*width]
					if packed != nil {
						packed = packed[decodePanel(right, packed, 0):]
					} else {
						for l := range d {
							copy(right[l*width:(l+1)*width], b[(k+p+l)*n+j:])
						}
					}
					if len(next) > 0 {
						next = correctPanel(c[j:], right, next, n, width, k+p, d)
					}
					for i := 0; i < g.count; i += mr {
						h := min(mr, g.count-i)
						left := w.panels.left[:h*d]
						for z := range h {
							s := g.values[4*((i+z)*g.width+p):]
							copyCoefficients(left[z*d:(z+1)*d], s)
						}
						panelProduct(table[(g.base+i)*width:], left, right, h, d, width, width)
					}
				}
				k += g.width
			}
			if narrow {
				accumulateBytes(c[j:], table, batch.refs, a.m, n, width, batch.num)
				continue
			}
			first := reduceRows(c[j:], table, batch.refs, a.m, n, width, batch.num)
			ids := batch.refs[2*first*batch.num:]
			for i := first; i < a.m; i++ {
				dst := c[i*n+j:][:width]
				for range batch.num {
					id, scale := rowCode(ids)
					ids = ids[2:]
					for t, x := range table[id*width : (id+1)*width] {
						dst[t] += scale * x
					}
				}
			}
		}
		corrections = next
		start += batch.depth
	}
}
