//go:build !armprobe || maskstreamprobe

package indexpanel

import "encoding/binary"

// MaskStream stores n-1 live bits per row in original order. The control
// uses one word per row and the same native unroll factor on arm64.
type MaskStream struct {
	tables   Pivot
	data     []byte
	m, width int
}

func (p *MaskStream) Bytes() int    { return len(p.data) + len(p.tables.mask.positions) }
func (p *MaskStream) WorkLen4() int { return p.tables.WorkLen4() }

// PackMaskStream accepts 28 or 32 distinct active columns, degree 16
// and 3..5 balanced groups. The pivot is always the last active column.
// No uncompressed row array or per-block padding is stored.
func PackMaskStream(cols []byte, m, k, d, groups int, compact bool) (*MaskStream, error) {
	if d != 16 || groups < 3 || groups > 5 {
		return nil, ErrShape
	}
	active, index, err := unionMap(cols, m, k, d)
	n := len(active)
	if err != nil || n != 28 && n != 32 {
		return nil, ErrShape
	}
	width := 32
	if compact {
		width = n - 1
	}
	u := &Union{positions: active, k: k, groups: groups}
	p := &MaskStream{tables: Pivot{mask: u, degree: d, mode: Pivot8}, m: m, width: width, data: make([]byte, (m*width+7)/8)}
	keep := uint32(1)<<(n-1) - 1
	var acc uint64
	at, shift := 0, 0
	for i := range m {
		var word uint32
		for _, x := range cols[i*d : (i+1)*d] {
			word |= 1 << index[x]
		}
		acc |= uint64(word&keep) << shift
		shift += width
		if shift >= 32 {
			binary.LittleEndian.PutUint32(p.data[at:], uint32(acc))
			acc >>= 32
			at += 4
			shift -= 32
		}
	}
	for ; at < len(p.data); at++ {
		p.data[at] = byte(acc)
		acc >>= 8
	}
	return p, nil
}

// A field of width 27..32 touches four or five bytes. Even the
// final partial group has enough bytes to use the first four.
func (p *MaskStream) word(i int) uint32 {
	start := i * p.width
	offset, shift := start/8, start&7
	data := p.data[offset:]
	z := binary.LittleEndian.Uint32(data) >> shift
	if shift+p.width > 32 {
		z |= uint32(data[4]) << (32 - shift)
	}
	return z & ((uint32(1) << p.width) - 1)
}

func (p *MaskStream) Mul4(dst []int32, b []int8, w []uint32) error {
	if p == nil || p.m <= 0 || len(b) != 4*p.tables.mask.k || len(dst) != 4*p.m || len(w) < p.WorkLen4() {
		return ErrShape
	}
	var starts, widths [5]int
	id := p.tables.laneTables(b, w, &starts, &widths)
	start := 0
	if id >= 0 {
		start = maskStreamRun(dst, p.data, w, p.m, p.width, id)
	}
	// At most one incomplete native block. Also serves as the
	// reference path on architectures without the specialized kernel.
	var scratch [32]uint32
	for start < p.m {
		n := min(len(scratch), p.m-start)
		for j := range n {
			scratch[j] = p.word(start + j)
		}
		if id >= 0 {
			unionRows(&dst[4*start], &scratch[0], &w[0], n, id)
		} else {
			unionGeneric(dst[4*start:], scratch[:n], w, p.tables.mask.groups, &starts, &widths)
		}
		start += n
	}
	return nil
}
