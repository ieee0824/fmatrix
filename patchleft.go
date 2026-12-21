package fmatrix

import (
	"encoding/binary"
	"math"
)

// PatchLeft owns a compressed A, including its exact sparse corrections.
// It retains neither the original matrix nor the full Dictionary. Several
// products may share the same immutable left operand.
type PatchLeft struct {
	m, k   int
	narrow bool
	data   []byte
}

// PackPatchLeft stores A alone using 8 or 16 bits per row reference.
// It returns false if the requested representation cannot preserve A.
// The 8-bit form supports up to 8 prototypes per group with scales
// ±2^e, -8 <= e <= 7. The 16-bit form accepts a wider range.
func (d *Dictionary) PackPatchLeft(referenceBits int) (*PatchLeft, bool) {
	if referenceBits != 8 && referenceBits != 16 {
		return nil, false
	}
	narrow := referenceBits == 8
	buf, ok := d.appendPatchLeft(nil, narrow)
	if !ok {
		return nil, false
	}
	// Do not keep capacity reserved while sorting or adding corrections.
	if cap(buf) != len(buf) {
		packed := make([]byte, len(buf))
		copy(packed, buf)
		buf = packed
	}
	return &PatchLeft{d.m, d.k, narrow, buf}, true
}

// Bytes includes both length words, references, padding and corrections.
func (p *PatchLeft) Bytes() int { return len(p.data) }

// ReferenceBits reports whether each row code takes 8 or 16 bits.
func (p *PatchLeft) ReferenceBits() int {
	if p.narrow {
		return 8
	}
	return 16
}

func (p *PatchLeft) split() (Row16, []byte) {
	end := 8 + int(binary.LittleEndian.Uint32(p.data))
	return Row16{p.m, p.k, p.data[8:end]}, p.data[end:]
}

// Unpack restores the original row-major A into dst. Multiplication and
// right-side encoding never call this method.
func (p *PatchLeft) Unpack(dst []float32) {
	if !shape(dst, p.m, p.k) {
		panic("fmatrix: invalid PatchLeft destination")
	}
	p.UnpackRows(dst, 0)
}

// UnpackRows restores a contiguous row interval starting at first.
// The destination length must be a multiple of the input depth.
// No other rows are materialized.
func (p *PatchLeft) UnpackRows(dst []float32, first int) {
	count := len(dst) / p.k
	if len(dst)%p.k != 0 || first < 0 || first > p.m-count {
		panic("fmatrix: invalid PatchLeft row interval")
	}
	if count == 0 {
		return
	}
	a, corr := p.split()
	a.unpackRows(dst, p.narrow, first, count)
	for len(corr) > 0 {
		id := binary.LittleEndian.Uint32(corr)
		if row := int(id&65535) - first; uint(row) < uint(count) {
			dst[row*p.k+int(id>>16)] += math.Float32frombits(binary.LittleEndian.Uint32(corr[4:]))
		}
		corr = corr[8:]
	}
}

// MulPatchLeft computes C = AB with an encoded A and dense row-major B.
// Use a separate workspace and destination for each concurrent caller.
func (w *DictionaryWorkspace) MulPatchLeft(c []float32, p *PatchLeft, b []float32, n int) {
	if !shape(c, p.m, n) || !shape(b, p.k, n) {
		panic("fmatrix: invalid PatchLeft product")
	}
	a, corr := p.split()
	w.mulRows(c, &a, b, n, nil, corr, p.narrow)
}

// visitRight reads only the batch descriptors from the compressed A.
// The array of 16 group descriptors has constant size for all shapes.
func (p *PatchLeft) visitRight(buf []byte, b []float32, n int, sizes []int) []byte {
	a, _ := p.split()
	var batch rowBatch
	for rest, start := a.data, 0; len(rest) > 0; start += batch.depth {
		rest = batch.readFormat(rest, p.m, p.narrow)
		buf = visitRightBatch(buf, b, n, sizes, start, batch.groups[:batch.num])
	}
	return buf
}

// PiRightPanelBytes gives the exact encoded size per successive eight
// columns, including a possible short final panel. No data is retained.
func (p *PatchLeft) PiRightPanelBytes(b []float32, n int) ([]int, bool) {
	if n < 1 || n > 8192 || !shape(b, p.k, n) {
		return nil, false
	}
	sizes := make([]int, (n+nr-1)/nr)
	p.visitRight(nil, b, n, sizes)
	return sizes, true
}

// AppendPi produces the same bytes as AppendPiPatch8 or AppendPiPatch16
// while reusing the prepared prefix. Compact controls the right side.
func (p *PatchLeft) AppendPi(dst []byte, b []float32, n int, compact bool) ([]byte, bool) {
	if n < 1 || n > 8192 || !shape(b, p.k, n) {
		return dst, false
	}
	out := append(dst, p.data...)
	if compact {
		return p.visitRight(out, b, n, nil), true
	}
	return appendRawRight(out, b), true
}

// PatchProduct shares an immutable PatchLeft and owns one packed B.
type PatchProduct struct {
	left  *PatchLeft
	n     int
	right []byte
}

// PackRight losslessly encodes B without copying the prepared A. The
// original B may be changed or released immediately after this call.
func (p *PatchLeft) PackRight(b []float32, n int) (*PatchProduct, bool) {
	if n < 1 || n > 8192 || !shape(b, p.k, n) {
		return nil, false
	}
	buf := p.visitRight(nil, b, n, nil)
	if cap(buf) != len(buf) {
		packed := make([]byte, len(buf))
		copy(packed, buf)
		buf = packed
	}
	return &PatchProduct{p, n, buf}, true
}

// RightBytes counts the bytes unique to this right operand.
func (p *PatchProduct) RightBytes() int { return len(p.right) }

// Bytes includes A. For a collection sharing the same A, count A once
// and add the RightBytes of the individual products.
func (p *PatchProduct) Bytes() int { return p.left.Bytes() + p.RightBytes() }

// AppendTo emits the complete compact Pi payload for the selected width.
func (p *PatchProduct) AppendTo(dst []byte) []byte {
	return append(append(dst, p.left.data...), p.right...)
}

// MulPatchProduct computes C = AB without materializing either input.
func (w *DictionaryWorkspace) MulPatchProduct(c []float32, p *PatchProduct) {
	if !shape(c, p.left.m, p.n) {
		panic("fmatrix: invalid PatchProduct destination")
	}
	a, corr := p.left.split()
	w.mulRows(c, &a, nil, p.n, p.right, corr, p.left.narrow)
}

// Unpack restores both matrices into disjoint destinations.
func (p *PatchProduct) Unpack(a, b []float32) {
	if !shape(a, p.left.m, p.left.k) || !shape(b, p.left.k, p.n) {
		panic("fmatrix: invalid patch product destination")
	}
	p.left.Unpack(a)
	aRows, _ := p.left.split()
	var batch rowBatch
	var buf [kr * nr]float32
	pos := 0
	for rest, start := aRows.data, 0; len(rest) > 0; start += batch.depth {
		rest = batch.readFormat(rest, p.left.m, p.left.narrow)
		for j := 0; j < p.n; j += nr {
			w, first := min(nr, p.n-j), start
			for _, g := range batch.groups[:batch.num] {
				for q := 0; q < g.width; q += kr {
					d := min(kr, g.width-q)
					pos = decodePanel(buf[:d*w], p.right, pos)
					for l := range d {
						copy(b[(first+l)*p.n+j:], buf[l*w:(l+1)*w])
					}
					first += d
				}
			}
		}
	}
}
