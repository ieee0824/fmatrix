package fmatrix

import (
	"encoding/binary"
	"slices"
)

// TileBytes splits rows of A and columns of B into stripes of at most 128.
// A nonzero is a byte value and a byte coordinate relative to its stripe.
// Each stripe stores k lists. Matching input stripes may share one copy.
type TileBytes struct {
	m, k, n, width int
	shared, split  int
	offsets        []int
	data           []uint16
}

// PackTileBytes losslessly encodes unsigned integer inputs up to 255. Valid
// tile widths are 16, 32, 64 and 128. With share=true, matching stripes
// of A and B^T are stored once, up to the first mismatch.
func PackTileBytes(a, b []float32, m, k, n, width int, share bool) (*TileBytes, bool) {
	if width < 16 || width > 128 || width&(width-1) != 0 || !unsignedPair(a, b, m, k, n) {
		return nil, false
	}
	p := &TileBytes{m: m, k: k, n: n, width: width}
	for side, src := range [][]float32{a, b} {
		count, stride, depth := m, k, 1
		if side == 1 {
			count, stride, depth = n, 1, n
			p.split = len(p.data)
		}
		for first := 0; first < count; first += width {
			size := min(width, count-first)
			if side == 1 && share && first+size <= m && size == min(width, m-first) {
				equal := true
				for r := first; r < first+size && equal; r++ {
					for l := range k {
						if a[r*k+l] != b[l*n+r] {
							equal = false
							break
						}
					}
				}
				if equal {
					p.offsets = append(p.offsets, p.offsets[first/width])
					p.shared++
					continue
				}
			}
			if side == 1 {
				share = false
			}
			p.offsets = append(p.offsets, len(p.data))
			for l := range k {
				head := len(p.data)
				p.data = append(p.data, 0)
				for r := range size {
					if v := src[(first+r)*stride+l*depth]; v != 0 {
						p.data = append(p.data, uint16(r)|uint16(v)<<8)
					}
				}
				p.data[head] = uint16(len(p.data) - head - 1)
			}
		}
	}
	return p, true
}

// Shared reports how many leading stripes are reused by B.
func (p *TileBytes) Shared() int { return p.shared }

// Bytes counts the wire header, counts and nonzero pairs.
func (p *TileBytes) Bytes() int { return 12 + 2*len(p.data) }

// LeftBytes assigns the shared prefix and global header to A.
func (p *TileBytes) LeftBytes() int { return 12 + 2*p.split }

// AppendTo appends tile width, A length in halfwords, shared stripe count,
// and both lists in depth order. The offset index is rebuilt by the Pi.
func (p *TileBytes) AppendTo(dst []byte) []byte {
	dst = slices.Grow(dst, p.Bytes())
	for _, v := range []int{p.width, p.split, p.shared} {
		dst = binary.LittleEndian.AppendUint32(dst, uint32(v))
	}
	for _, v := range p.data {
		dst = binary.LittleEndian.AppendUint16(dst, v)
	}
	return dst
}

// Unpack restores A and B including all zero positions.
func (p *TileBytes) Unpack(a, b []float32) {
	if !shape(a, p.m, p.k) || !shape(b, p.k, p.n) {
		panic("fmatrix: invalid tile destinations")
	}
	offset := 0
	for side, dst := range [][]float32{a, b} {
		count, stride, depth := p.m, p.k, 1
		if side == 1 {
			count, stride, depth = p.n, 1, p.n
		}
		clear(dst)
		for start := 0; start < count; start += p.width {
			src := p.data[p.offsets[offset]:]
			offset++
			for l := range p.k {
				end := int(src[0]) + 1
				for _, v := range src[1:end] {
					dst[(start+int(v&255))*stride+l*depth] = float32(v >> 8)
				}
				src = src[end:]
			}
		}
	}
}

// Mul accumulates one output tile at a time from nonzero outer products.
// The dense working set is width^2 integers. Even matching stripes use
// the full product, so storage sharing does not require symmetry in C.
func (p *TileBytes) Mul(c []float32) {
	if !shape(c, p.m, p.n) {
		panic("fmatrix: invalid tile output")
	}
	d := p.width
	var tmp [128 * 128]uint32
	tile := tmp[:d*d]
	right := (p.m + d - 1) / d
	for i := 0; i < p.m; i += d {
		for j := 0; j < p.n; j += d {
			clear(tile)
			a, b := p.offsets[i/d], p.offsets[right+j/d]
			for range p.k {
				endA, endB := a+1+int(p.data[a]), b+1+int(p.data[b])
				aa, bb := p.data[a+1:endA], p.data[b+1:endB]
				if len(bb) > 0 {
					for _, x := range aa {
						pos := int(x&255) * d
						row := tile[pos : pos+d]
						u := uint32(x >> 8)
						for _, y := range bb {
							row[y&255] += u * uint32(y>>8)
						}
					}
				}
				a, b = endA, endB
			}
			for r := range min(d, p.m-i) {
				for q, x := range tile[r*d : r*d+min(d, p.n-j)] {
					c[(i+r)*p.n+j+q] = float32(x)
				}
			}
		}
	}
}
